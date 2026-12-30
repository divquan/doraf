package agents

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/divquan/doraf/apps/api-go/internal/agents/agentsdb"
	"github.com/divquan/doraf/apps/api-go/internal/identity"
	"github.com/divquan/doraf/apps/api-go/internal/platform/db"
	"github.com/divquan/doraf/apps/api-go/internal/platform/httpx"
	"github.com/divquan/doraf/apps/api-go/internal/platform/phone"
)

// reservedSlugs could be mistaken for Dashchecker itself.
var reservedSlugs = []string{
	"www", "app", "api", "admin", "auth", "dashboard", "recover", "static", "assets", "waec",
	"bece", "wassce", "dashchecker", "paystack", "support", "official", "help",
}

const defaultTheme = "default"

type look struct {
	StoreName      *string `json:"storeName"`
	Tagline        *string `json:"tagline"`
	LogoURL        *string `json:"logoUrl"`
	BannerURL      *string `json:"bannerUrl"`
	WhatsappNumber *string `json:"whatsappNumber"`
	ThemePreset    string  `json:"themePreset"`
	Announcement   *string `json:"announcement"`
}

type channel struct {
	Type       string  `json:"type"`
	PublicID   string  `json:"publicId"`
	Slug       *string `json:"slug"`
	WebSalesID string  `json:"webSalesId"`
}

type storefront struct {
	channel
	Path         string `json:"path"`
	SubdomainURL string `json:"subdomainUrl"`
	look
}

func newChannel(slug *string, webSalesID string) channel {
	return channel{"WEB", cmp.Or(text(slug), webSalesID), slug, webSalesID}
}

func text(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func (s *Service) storefront(ctx context.Context, agentID string) (storefront, error) {
	row, err := s.queries.GetStorefront(ctx, agentID)
	if err != nil {
		return storefront{}, err
	}
	channel := newChannel(row.Slug, row.WebSalesID)
	return storefront{
		channel, "/buy/" + row.WebSalesID, storefrontAddress(s.config.StorefrontURL, channel.PublicID),
		look{
			row.StoreName, row.Tagline, row.LogoUrl, row.BannerUrl, row.WhatsappNumber,
			cmp.Or(text(row.ThemePreset), defaultTheme), row.Announcement,
		},
	}, nil
}

// storefrontAddress puts a store on its own subdomain of the storefront.
func storefrontAddress(root, publicID string) string {
	address, err := url.Parse(root)
	if err != nil {
		return ""
	}
	host := strings.TrimPrefix(address.Hostname(), "www.")
	if host == "127.0.0.1" || strings.HasSuffix(host, ".localhost") {
		host = "localhost"
	}
	if port := address.Port(); port != "" {
		host += ":" + port
	}
	return address.Scheme + "://" + publicID + "." + host
}

func (s *Service) showStorefront(w http.ResponseWriter, r *http.Request, agent identity.Agent) error {
	store, err := s.storefront(r.Context(), agent.ID)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusOK, store)
}

var (
	slugPattern     = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	whatsappPattern = regexp.MustCompile(`^\+?[0-9 ()-]+$`)
)

func isSlug(value string) bool { return len(value) >= 3 && slugPattern.MatchString(value) }

func isWhatsappNumber(value string) bool {
	count := len(phone.Digits(value))
	return whatsappPattern.MatchString(value) && count >= 9 && count <= 15
}

// isImageAddress accepts only addresses that a buyer's browser can load safely.
func isImageAddress(value string) bool {
	address, err := url.Parse(value)
	return err == nil && address.Scheme == "https" && address.Host != "" && address.User == nil
}

func readStorefront(f *httpx.Fields) agentsdb.UpdateStorefrontParams {
	image := httpx.Check("must be an https:// address", isImageAddress)
	return agentsdb.UpdateStorefrontParams{
		Slug: f.OptionalText("slug",
			httpx.Check("Slug must be 3-30 lowercase alphanumeric characters with single hyphens", isSlug),
			httpx.MaxLength(30)),
		StoreName: f.OptionalText("storeName", httpx.MaxLength(60)),
		Tagline:   f.OptionalText("tagline", httpx.MaxLength(120)),
		LogoUrl:   f.OptionalText("logoUrl", image, httpx.MaxLength(255)),
		BannerUrl: f.OptionalText("bannerUrl", image, httpx.MaxLength(255)),
		WhatsappNumber: f.OptionalText("whatsappNumber",
			httpx.Check("must be a phone number with 9 to 15 digits", isWhatsappNumber),
			httpx.MaxLength(20)),
		ThemePreset: f.OptionalText("themePreset",
			httpx.Check("must be one of the following values: "+defaultTheme,
				func(value string) bool { return value == defaultTheme })),
		Announcement: f.OptionalText("announcement", httpx.MaxLength(200)),
	}
}

func (s *Service) updateStorefront(w http.ResponseWriter, r *http.Request, agent identity.Agent) error {
	change, err := httpx.Body(r, readStorefront)
	if err != nil {
		return err
	}
	for _, field := range []*string{change.StoreName, change.Tagline, change.Announcement} {
		if field != nil {
			*field = strings.TrimSpace(*field)
		}
	}
	slug := text(change.Slug)
	if slices.Contains(reservedSlugs, slug) {
		return httpx.BadRequest("Slug '" + slug + "' is reserved.")
	}
	change.ID = agent.ID
	err = s.queries.UpdateStorefront(r.Context(), change)
	if db.Violates(err, "agent_slug_key") {
		return httpx.Conflict("Slug '" + slug + "' is already taken by another merchant.")
	} else if err != nil {
		return err
	}
	return s.showStorefront(w, r, agent)
}

// visitStorefront is what a buyer sees.
func (s *Service) visitStorefront(w http.ResponseWriter, r *http.Request) error {
	notFound := httpx.NotFound("Sales channel not found")
	identifier := r.PathValue("identifier")
	if strings.Contains(identifier, "\x00") {
		return notFound
	}
	row, err := s.queries.ResolveStorefront(r.Context(), identifier)
	if errors.Is(err, pgx.ErrNoRows) {
		return notFound
	} else if err != nil {
		return err
	}
	products, err := s.queries.ListProductsOnSale(r.Context(), row.ID)
	if err != nil {
		return err
	}
	type seller struct {
		DisplayName string `json:"displayName"`
		look
	}
	storeName := cmp.Or(text(row.StoreName), row.Name)
	return httpx.JSON(w, http.StatusOK, struct {
		Channel  channel                          `json:"channel"`
		Agent    seller                           `json:"agent"`
		Products []agentsdb.ListProductsOnSaleRow `json:"products"`
	}{
		newChannel(row.Slug, row.WebSalesID),
		seller{row.Name, look{
			&storeName, row.Tagline, row.LogoUrl, row.BannerUrl, row.WhatsappNumber,
			cmp.Or(text(row.ThemePreset), defaultTheme), row.Announcement,
		}},
		products,
	})
}
