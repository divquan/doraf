/**
 * Where buyers find a store. This app's own setting wins over the address from
 * the API, which may not know the public domain. The NEXT_PUBLIC_ name is the
 * only one that reaches the browser, so set both when building.
 */
function storefrontRoot(fallback?: string): URL {
  const address =
    process.env.NEXT_PUBLIC_DASHCHECKER_STOREFRONT_URL ||
    process.env.DASHCHECKER_STOREFRONT_URL ||
    fallback ||
    "http://localhost:3003"
  try {
    return new URL(address.startsWith("http") ? address : `https://${address}`)
  } catch {
    return new URL("https://dashchecker.app")
  }
}

function rootHost(url: URL): string {
  const { hostname, port } = url
  const local =
    hostname === "localhost" ||
    hostname === "127.0.0.1" ||
    hostname.endsWith(".localhost")
  const host = local
    ? "localhost"
    : hostname.split(".").slice(-2).join(".") || hostname
  return port ? `${host}:${port}` : host
}

/** What follows a store's name in its address: ".dashchecker.com". */
export function storeSuffix(fallback?: string): string {
  return `.${rootHost(storefrontRoot(fallback))}`
}

export function storeUrl(name: string, fallback?: string): string {
  const root = storefrontRoot(fallback)
  return `${root.protocol}//${name.trim()}.${rootHost(root)}`
}

/** A page of the public site, such as the terms. */
export function sitePage(path: string): string {
  return new URL(path, storefrontRoot()).toString()
}
