# Dashchecker

Agents in Ghana sell WAEC results-checker vouchers through their own online
store. Buyers pay with Mobile Money and get their vouchers by SMS at once.

| Path                    | What it is                                          | Local address         |
| ----------------------- | --------------------------------------------------- | --------------------- |
| `apps/storefront`       | Where buyers shop (Next.js)                         | http://localhost:3003 |
| `apps/agent`            | Where agents run their store (Next.js)              | http://localhost:3002 |
| `apps/admin`            | Where staff run the business (Next.js)              | http://localhost:3001 |
| `apps/api`              | Everything behind them: one small Go service        | http://localhost:3000 |
| `packages/ui`           | The design system the three web apps share          |                       |
| `packages/api-contract` | Tests that use the API from outside, as an app does |                       |

Start with [local development](docs/development.md). Product rules and decisions
are in [docs](docs/README.md), and going live is in the
[deployment to-do](docs/planning/deployment-todo.md).
