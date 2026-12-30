// Package operations records what every domain must record: who did what, which
// work must follow, and which requests were already carried out. All of it is
// written in the transaction that makes the change.
package operations

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json/v2"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/divquan/doraf/apps/api-go/internal/operations/operationsdb"
	"github.com/divquan/doraf/apps/api-go/internal/platform/db"
	"github.com/divquan/doraf/apps/api-go/internal/platform/httpx"
)

// Actor is the member of staff responsible for a change.
type Actor struct {
	ID       string
	Role     string
	Strength string // how they signed in
}

type AuditEvent struct {
	Action     string
	EntityType string
	EntityID   string
	Reason     string
	Metadata   any // never secrets, codes, or phone numbers
}

// Audit records a sensitive action. Audit events can never be changed.
func Audit(ctx context.Context, tx pgx.Tx, actor Actor, event AuditEvent) error {
	metadata, err := encode(event.Metadata)
	if err != nil {
		return err
	}
	return operationsdb.New(tx).InsertAuditEvent(ctx, operationsdb.InsertAuditEventParams{
		ActorInternalUserID:    actor.ID,
		ActorRole:              actor.Role,
		Action:                 event.Action,
		EntityType:             event.EntityType,
		EntityID:               event.EntityID,
		Reason:                 event.Reason,
		AuthenticationStrength: actor.Strength,
		RequestID:              httpx.RequestID(ctx),
		SafeMetadata:           metadata,
	})
}

// FindAudit returns who did something, and the ID of the request they made.
func FindAudit(ctx context.Context, tx pgx.Tx, action, entityID string) (Actor, string, error) {
	found, err := operationsdb.New(tx).FindAuditEvent(ctx, operationsdb.FindAuditEventParams{
		Action: action, EntityID: entityID,
	})
	return Actor{found.ActorInternalUserID, found.ActorRole, found.AuthenticationStrength}, found.RequestID, err
}

type OutboxEvent struct {
	Type          string // one of EventTypes
	AggregateType string
	AggregateID   string
	Version       int32
	Payload       any // IDs only
	AvailableAt   *time.Time
}

// Enqueue saves work for a Worker to do after the transaction, which must come
// from db.InTx, commits. The same event for the same version is saved once.
func Enqueue(ctx context.Context, q db.Querier, event OutboxEvent) error {
	if !slices.Contains(EventTypes, event.Type) {
		return fmt.Errorf("unknown event type %q", event.Type)
	}
	payload, err := encode(event.Payload)
	if err != nil {
		return err
	}
	db.AfterCommit(q, wakeWorkers)
	return operationsdb.New(q).InsertOutboxEvent(ctx, operationsdb.InsertOutboxEventParams{
		EventType:        event.Type,
		AggregateType:    event.AggregateType,
		AggregateID:      event.AggregateID,
		AggregateVersion: event.Version,
		Payload:          payload,
		AvailableAt:      event.AvailableAt,
	})
}

func encode(value any) ([]byte, error) {
	if value == nil {
		return []byte("{}"), nil
	}
	return json.Marshal(value, json.Deterministic(true))
}

// Request identifies one request that a caller may send again.
type Request struct {
	Scope     string // who is asking, and for what
	Key       string // from the Idempotency-Key header
	Operation string
	Content   any // a different request may not reuse the key
}

// Once claims a request. If it was already carried out, the result is what it
// made, and the caller must return that instead. A second copy sent at the same
// moment waits here for the first to commit.
func Once(ctx context.Context, tx pgx.Tx, request Request) (madeEarlier string, err error) {
	content, err := json.Marshal(request.Content, json.Deterministic(true))
	if err != nil {
		return "", err
	}
	fingerprint := sha256.Sum256(content)
	queries := operationsdb.New(tx)
	claimed, err := queries.ClaimIdempotencyKey(ctx, operationsdb.ClaimIdempotencyKeyParams{
		Scope: request.Scope, Key: request.Key, Operation: request.Operation,
		RequestFingerprint: fingerprint[:],
	})
	if err != nil || claimed == 1 {
		return "", err
	}
	record, err := queries.GetIdempotencyRecord(ctx, operationsdb.GetIdempotencyRecordParams{
		Scope: request.Scope, Key: request.Key,
	})
	if err != nil {
		return "", err
	}
	if record.Operation != request.Operation || !bytes.Equal(record.RequestFingerprint, fingerprint[:]) {
		return "", httpx.Conflict("Idempotency key is already bound to a different request")
	}
	if record.OutcomeReference == nil {
		return "", httpx.Conflict("An identical request is already in progress")
	}
	return *record.OutcomeReference, nil
}

// Done records what a claimed request made.
func Done(ctx context.Context, tx db.Querier, request Request, made string) error {
	return operationsdb.New(tx).RecordOutcome(ctx, operationsdb.RecordOutcomeParams{
		Scope: request.Scope, Key: request.Key, OutcomeReference: made,
	})
}
