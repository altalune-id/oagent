# oagent marketing site

A prerendered, bilingual marketing site for oagent: English at `https://altalune.id/oagent/`, Indonesian at `https://altalune.id/oagent/id/`. Vue 3 on the Vite+ core, prerendered by vite-ssg, served by Cloudflare Workers static assets. It is not embedded in the oagent binary.

## Commands

The package is part of the root pnpm workspace. Run `pnpm install` at the repo root, then either `pnpm --filter @oagent/marketing <script>` from the root or `pnpm exec vp <command>` from this folder. No global `vp` is needed.

| Script            | From this folder                   | Does                                                  |
| ----------------- | ---------------------------------- | ----------------------------------------------------- |
| `dev`             | `pnpm exec vp dev`                 | dev server                                            |
| `build`           | `pnpm exec vp run build`           | prerenders `dist/index.html` and `dist/id/index.html` |
| `preview`         | `pnpm exec vp preview`             | serves `dist/` at `http://localhost:4173/oagent/`     |
| `test`            | `pnpm exec vp run test`            | unit tests                                            |
| `test:build`      | `pnpm exec vp run test:build`      | build, then check the files in `dist/`                |
| `typecheck`       | `pnpm exec vp run typecheck`       | `vue-tsc`                                             |
| `storybook`       | `pnpm exec vp run storybook`       | Storybook at `http://localhost:6008`                  |
| `build-storybook` | `pnpm exec vp run build-storybook` | static Storybook in `storybook-static/`               |
|                   | `pnpm exec vp exec wrangler dev`   | serves `dist/` through the Worker locally, no deploy  |

The root `pnpm lint` lints and formats this package. In this package only, `vite` is an alias of the Vite+ core; bump it together with `vite-plus`.

Shared, app-agnostic code lives in `src/shared/`. It holds no app name, domain or currency.

## Noindex switch

The site ships with `noindex` on: a `robots` meta tag in both pages, and `X-Robots-Tag: noindex` for `/oagent/*` in `dist/_headers`.

- `VITE_SITE_NOINDEX` unset, or any value except `false`: noindex on.
- `VITE_SITE_NOINDEX=false pnpm exec vp run build`: both signals are gone.

Precondition for turning it off: `https://altalune.id/robots.txt` returns 200 or 404. Any other status, such as a 5xx, makes Google treat the whole host as disallowed.

## Sitemap

The build writes `dist/sitemap.xml` with both pages and their hreflang alternates. There is no `robots.txt` under `/oagent/`: crawlers read it only at the host root.

1. At launch, submit `https://altalune.id/oagent/sitemap.xml` in Search Console.
2. When the hub ships, add `Sitemap: https://altalune.id/oagent/sitemap.xml` to its `robots.txt`.

## Deploy

`.github/workflows/marketing.yml` runs when a push or pull request touches the site. Its `site` job lints, typechecks, tests and builds the site; its `deploy` job then deploys it, on pushes to `main` only. Pull requests never deploy.

Prerequisite: a proxied DNS record for the apex `altalune.id`. Worker routes run only on proxied traffic. The app host `oagent.altalune.id` is not touched.

| Input                            | Kind             | Use                                                      |
| -------------------------------- | ---------------- | -------------------------------------------------------- |
| `CLOUDFLARE_MARKETING_API_TOKEN` | Actions secret   | passed to Wrangler as `CLOUDFLARE_API_TOKEN`             |
| `CLOUDFLARE_ACCOUNT_ID`          | Actions secret   | the Cloudflare account that owns the Worker              |
| `VITE_SITE_NOINDEX`              | Actions variable | unset keeps noindex on; `false` turns it off (see above) |

To turn noindex off at launch: check the `robots.txt` precondition above, set the Actions variable `VITE_SITE_NOINDEX` to `false`, then re-run the `deploy` job of the latest `marketing` run on `main`.

The owner can still deploy by hand from this folder:

1. `pnpm exec vp run build`
2. `pnpm exec vp exec wrangler deploy`
