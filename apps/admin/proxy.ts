import { NextRequest, NextResponse } from "next/server"

const sessionCookieName = "dashchecker_internal_session"
const workspacePaths = [
  "/dashboard",
  "/inventory",
  "/orders",
  "/withdrawals",
  "/refunds",
  "/agents",
  "/operators",
  "/settings",
]

export function proxy(request: NextRequest) {
  if (
    workspacePaths.some((path) => request.nextUrl.pathname.startsWith(path)) &&
    !request.cookies.get(sessionCookieName)
  ) {
    return NextResponse.redirect(new URL("/login", request.url))
  }
  return NextResponse.next()
}

export const config = {
  matcher: [
    "/dashboard/:path*",
    "/inventory/:path*",
    "/orders/:path*",
    "/withdrawals/:path*",
    "/refunds/:path*",
    "/agents/:path*",
    "/operators/:path*",
    "/settings/:path*",
  ],
}
