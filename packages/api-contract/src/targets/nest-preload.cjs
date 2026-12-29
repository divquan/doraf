// Loaded into the current NestJS API with `node --require`. It points the hard
// coded provider URLs at the fake servers and stands in for Google Cloud Tasks,
// so the application code runs unchanged and nothing leaves this machine.
"use strict"

const Module = require("node:module")

const routes = JSON.parse(process.env.CONTRACT_PROVIDER_ROUTES)
const realFetch = globalThis.fetch

globalThis.fetch = (input, init) => {
  const url = String(input)
  const match = Object.entries(routes).find(([from]) => url.startsWith(from))
  if (!match) {
    return Promise.reject(new Error(`Contract suite blocked ${url}`))
  }
  return realFetch(match[1] + url.slice(match[0].length), init)
}

const TASK_LATENCY_MS = 50
const TASK_ATTEMPTS = 5

class CloudTasksClient {
  queuePath(project, location, queue) {
    return `projects/${project}/locations/${location}/queues/${queue}`
  }

  async createTask({ task }) {
    await sleep(TASK_LATENCY_MS)
    void deliver(task.httpRequest)
    return [{}]
  }
}

async function deliver(request) {
  for (let attempt = 1; attempt <= TASK_ATTEMPTS; attempt += 1) {
    await sleep(attempt * 20)
    try {
      const response = await realFetch(process.env.CONTRACT_TASK_URL, {
        method: "POST",
        headers: {
          ...request.headers,
          authorization: `Bearer ${process.env.CONTRACT_TASK_TOKEN}`,
        },
        body: Buffer.from(request.body, "base64"),
      })
      if (response.ok) return
    } catch {
      // The consumer is restarting or gone; try again like Cloud Tasks does.
    }
  }
}

function sleep(milliseconds) {
  return new Promise((resolve) => setTimeout(resolve, milliseconds))
}

/** Accepts the suite's token, and reports a wrong audience like Google does. */
class OAuth2Client {
  async verifyIdToken({ idToken, audience }) {
    if (idToken === "contract-wrong-audience") {
      throw new Error("Wrong recipient, payload audience != requiredAudience")
    }
    const email =
      idToken === process.env.CONTRACT_TASK_TOKEN
        ? process.env.CLOUD_TASKS_SERVICE_ACCOUNT_EMAIL
        : idToken === "contract-wrong-account"
          ? "someone-else@contract.iam.gserviceaccount.com"
          : null
    if (!email) throw new Error("Invalid token signature")
    return {
      getPayload: () => ({
        aud: audience,
        iss: "https://accounts.google.com",
        email,
        email_verified: true,
      }),
    }
  }
}

const stubs = {
  "@google-cloud/tasks": { CloudTasksClient },
  "google-auth-library": { OAuth2Client },
}
const load = Module._load
Module._load = function (request, ...rest) {
  return stubs[request] ?? load.call(this, request, ...rest)
}
