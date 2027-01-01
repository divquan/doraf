import { NextRequest } from "next/server"
import {
  ApiError,
  apiJson,
  apiRequest,
  noStoreJson,
  requireSameOrigin,
  routeError,
  setAgentSession,
  setRegistrationSession,
} from "@/lib/agent-api"

export async function POST(request: NextRequest) {
  try {
    requireSameOrigin(request)
    const result = (await apiJson(
      await apiRequest("/agent-auth/login/verify", {
        method: "POST",
        body: JSON.stringify(await request.json()),
      })
    )) as { expiresAt: string } & (
      | { token: string }
      // The number has no account yet. This opens one.
      | { registrationToken: string }
    )
    const isNew = "registrationToken" in result
    const response = noStoreJson({ isNew })
    if (isNew) {
      setRegistrationSession(
        response,
        result.registrationToken,
        result.expiresAt
      )
    } else {
      setAgentSession(response, result.token, result.expiresAt)
    }
    return response
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) {
      return noStoreJson(
        {
          message:
            "That code is wrong or too old. Use the one in our newest text, or ask for a new code.",
        },
        { status: 401 }
      )
    }
    return routeError(error, "Sign in could not be completed")
  }
}
