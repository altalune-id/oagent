# Changelog

## [0.1.10](https://github.com/altalune-id/oagent/compare/v0.1.9...v0.1.10) (2026-12-26)


### Features

* **console:** show the widget preview as a whole page, with Expand ([e19fa8d](https://github.com/altalune-id/oagent/commit/e19fa8d9bf4e77d5e5616d0d70b0def3eba7df89))

## [0.1.9](https://github.com/altalune-id/oagent/compare/v0.1.8...v0.1.9) (2026-12-25)


### Features

* **marketing:** show website chat and OpenAI SDK support ([09deb60](https://github.com/altalune-id/oagent/commit/09deb6095ec4dea9cfa0ca9aefc9bf92f515eda8))
* **runtime:** summarize the oldest messages of a long chat ([59308dc](https://github.com/altalune-id/oagent/commit/59308dcd79449fe1557a4e02573b9d212746bdf3))

## [0.1.8](https://github.com/altalune-id/oagent/compare/v0.1.7...v0.1.8) (2026-12-25)


### Features

* **widget:** serve the widget script from a separate host ([4edcd87](https://github.com/altalune-id/oagent/commit/4edcd87507d087e2f3eb4259b5ae90db5607edce))

## [0.1.7](https://github.com/altalune-id/oagent/compare/v0.1.6...v0.1.7) (2026-12-25)


### Features

* **dataplane:** add an OpenAI-compatible endpoint for agents ([d9452fe](https://github.com/altalune-id/oagent/commit/d9452fefc1bde702e22be2ae2b314c839551df8e))
* **widget:** show tool results as cards ([0987833](https://github.com/altalune-id/oagent/commit/0987833e4523479f6316b14fd5be4f10c8f3903a))

## [0.1.6](https://github.com/altalune-id/oagent/compare/v0.1.5...v0.1.6) (2026-12-25)


### Features

* **console:** add the website chat pages with a playground and snippets ([#191](https://github.com/altalune-id/oagent/issues/191)) ([26248f0](https://github.com/altalune-id/oagent/commit/26248f029c0caa86d9983e5ff273f95ddb82801f))
* **widget:** add the browser API for website chats ([#188](https://github.com/altalune-id/oagent/issues/188)) ([72b404f](https://github.com/altalune-id/oagent/commit/72b404fef588d965d087ae30c23098dee425769d))
* **widget:** add the website chat as a page script and an iframe ([#190](https://github.com/altalune-id/oagent/issues/190)) ([2558e6e](https://github.com/altalune-id/oagent/commit/2558e6e5a663080d712de85dec40a306b93da44a))
* **widget:** add widget settings, visitor limits and the rules for website chats ([#185](https://github.com/altalune-id/oagent/issues/185)) ([82f465f](https://github.com/altalune-id/oagent/commit/82f465f5e89c0d01bbf43c2c4ffb5c1ee086ed0d))


### Bug Fixes

* **runtime:** give every message its own id within a thread ([#189](https://github.com/altalune-id/oagent/issues/189)) ([ebefef8](https://github.com/altalune-id/oagent/commit/ebefef879f4b8afb7385c7289a8459cfcb1f0e22))


### Tests

* **dataplane:** wait for the run slot before checking an idempotent retry ([#187](https://github.com/altalune-id/oagent/issues/187)) ([f1679db](https://github.com/altalune-id/oagent/commit/f1679dbfeeb4e460a022abba36b0f5181002bcf9))

## [0.1.5](https://github.com/altalune-id/oagent/compare/v0.1.4...v0.1.5) (2026-12-24)


### Bug Fixes

* **auth:** end the session when signing out of a support visit ([#180](https://github.com/altalune-id/oagent/issues/180)) ([74193e1](https://github.com/altalune-id/oagent/commit/74193e1656529fabd71b4978b47a5f7fd5a19b6a))
* **run:** keep repeated API and Try it messages from failing on a reused connection ([#184](https://github.com/altalune-id/oagent/issues/184)) ([4f6e05f](https://github.com/altalune-id/oagent/commit/4f6e05f4deb61225b612c7c56d47787aace7b21f))
* **run:** stop a cancelled run at once and keep long messages whole ([#183](https://github.com/altalune-id/oagent/issues/183)) ([b98394d](https://github.com/altalune-id/oagent/commit/b98394d74287ff25101a44a09e6161bfc6437054))

## [0.1.4](https://github.com/altalune-id/oagent/compare/v0.1.3...v0.1.4) (2026-12-23)


### Features

* **config:** separate oidc client for integrations ([cba859b](https://github.com/altalune-id/oagent/commit/cba859b23592b20eeae1a915e748db63fbeae388))

## [0.1.3](https://github.com/altalune-id/oagent/compare/v0.1.2...v0.1.3) (2026-12-22)


### Features

* connect WhatsApp through GOpenWA sign-in and register the webhook for you ([fa8d846](https://github.com/altalune-id/oagent/commit/fa8d84625f07b59acef0f715b1776445dc5d030f))


### Bug Fixes

* **deps:** bump oidcrp and oauthrs to v0.1.0 ([#171](https://github.com/altalune-id/oagent/issues/171)) ([0bd2d6b](https://github.com/altalune-id/oagent/commit/0bd2d6b634168b4726c0b934d3f3f73b861ddfa8))

## [0.1.2](https://github.com/altalune-id/oagent/compare/v0.1.1...v0.1.2) (2026-12-22)


### Features

* connect MCP servers with OAuth through an Integrations page ([8a7408a](https://github.com/altalune-id/oagent/commit/8a7408a3771cc2614b7d54668729d004115bf1bc))
* **console:** page long threads and runs, and keep chat views at the bottom ([#166](https://github.com/altalune-id/oagent/issues/166)) ([be87552](https://github.com/altalune-id/oagent/commit/be87552ae943c40973b3279617a4fe6081405f8a))
* invite-first cloud signup ([#165](https://github.com/altalune-id/oagent/issues/165)) ([4e586f3](https://github.com/altalune-id/oagent/commit/4e586f361b2a0a163b0b24b455027a91867a2c70))
* sign in the CLI with OAuth on cloud and refuse tokens on identity RPCs ([7634af0](https://github.com/altalune-id/oagent/commit/7634af0c6cc52b2865fe4bce0ac2b684e6946fd5))


### Performance Improvements

* **run:** sum thread totals in SQL instead of loading every run ([#168](https://github.com/altalune-id/oagent/issues/168)) ([f283096](https://github.com/altalune-id/oagent/commit/f28309630c15de03ca885c6fdaf1452a2ba14af1))

## [0.1.1](https://github.com/altalune-id/oagent/compare/v0.1.0...v0.1.1) (2026-12-19)


### Features

* limits, audit log, support visits, admin console and custom roles ([7402a29](https://github.com/altalune-id/oagent/commit/7402a29fe6347a7b0a95870b19be348f374f0c42))


### Bug Fixes

* **marketing:** link the footer terms and privacy to the oagent app ([#160](https://github.com/altalune-id/oagent/issues/160)) ([1caaca3](https://github.com/altalune-id/oagent/commit/1caaca3911fd67b23a8e0e7d3c0c465906dc46f7))

## 0.1.0 (2026-12-15)


### Features

* **deploy:** self-host with Docker Compose ([#153](https://github.com/altalune-id/oagent/issues/153)) ([abbd62f](https://github.com/altalune-id/oagent/commit/abbd62fff4172c3364bfb586d4df2897b5256c59))
* **legal:** rewrite the built-in terms and privacy pages and name a contact email ([#155](https://github.com/altalune-id/oagent/issues/155)) ([1da3c3a](https://github.com/altalune-id/oagent/commit/1da3c3a9115260953d955abaae750bc247849d1b))
* **mcp:** serve the full tool set over stdio as a system session pinned to one org ([#154](https://github.com/altalune-id/oagent/issues/154)) ([bc0dd45](https://github.com/altalune-id/oagent/commit/bc0dd456d8a50a3c2975a6546a81d8521f39b279))
