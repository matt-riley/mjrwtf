# Changelog

## Unreleased

* Before upgrading, check that BASE_URL is an HTTP(S) origin, DB_TIMEOUT is positive, LOG_LEVEL is debug, info, warn or error and LOG_FORMAT is json or pretty. Invalid settings now stop startup. Run migrations before checking readiness.

## [0.11.17](https://github.com/matt-riley/mjrwtf/compare/mjrwtf-v0.11.16...mjrwtf-v0.11.17) (2026-12-30)


### Bug Fixes

* **api:** return stable JSON errors and advertise allowed methods ([9e81db6](https://github.com/matt-riley/mjrwtf/commit/9e81db6b85b4711326f26921ca73f9732b59d6ce))
* **api:** return stable JSON errors and advertise allowed methods ([a42a8b4](https://github.com/matt-riley/mjrwtf/commit/a42a8b413c6b0286ae2cff2145a1ef87bbd41877))
* **build:** align lint tooling, remove the global generation lock and enforce tidy modules ([479b987](https://github.com/matt-riley/mjrwtf/commit/479b9878612cc8d14167674e710c56caf827b79b))
* **build:** align lint tooling, remove the global generation lock and enforce tidy modules ([42cd242](https://github.com/matt-riley/mjrwtf/commit/42cd24236b5ad5cd52c379d1b2d973d45c416c29))
* **build:** install pinned linter through Go module verification ([8fde769](https://github.com/matt-riley/mjrwtf/commit/8fde7693deeab275ecae68ed6d93c475f014eec1))
* **checker:** preserve confirmed status and stop work on cancellation ([61130ea](https://github.com/matt-riley/mjrwtf/commit/61130ead58c82f8677561efe3db46f9452742ca1))
* **checker:** preserve confirmed status and stop work on cancellation ([802e680](https://github.com/matt-riley/mjrwtf/commit/802e6800c31581c398d823d642658df0b29a7180))
* **ci:** gate releases on race and image checks and serialize tag promotion ([704a519](https://github.com/matt-riley/mjrwtf/commit/704a519b3e21cd4369d1e8d32c31706ea07fc6e3))
* **ci:** gate releases on race and image checks and serialize tag promotion ([5f575c5](https://github.com/matt-riley/mjrwtf/commit/5f575c56f8cc7dd5e0836a3faf9e9d9ed904ee8a))
* **docker:** persist SQLite, rebuild on upgrade and allow graceful shutdown ([2780d4c](https://github.com/matt-riley/mjrwtf/commit/2780d4c75e2610e5391f6267c6c2b95f340a5bb1))
* **docker:** persist SQLite, rebuild on upgrade and allow graceful shutdown ([1e631c7](https://github.com/matt-riley/mjrwtf/commit/1e631c739f1623f237dc91dd0a30f03c815df4a1))
* **server:** validate startup settings and require migrations for readiness ([40ca3fd](https://github.com/matt-riley/mjrwtf/commit/40ca3fd7a8b6d455724c04f33bb71878505269f1))
* **server:** validate startup settings and require migrations for readiness ([bfc1a69](https://github.com/matt-riley/mjrwtf/commit/bfc1a69d52fd4e3ec1a3805f8a503df74592339f))
* **sqlite:** isolate analytics reads and batch large link deletions ([aa244b0](https://github.com/matt-riley/mjrwtf/commit/aa244b0190fed87e4dae8f8739012683978efb7f))
* **sqlite:** isolate analytics reads and batch large link deletions ([3b69745](https://github.com/matt-riley/mjrwtf/commit/3b69745e98c01c090105e7561902c8710ab25903))
* **tui:** fit terminal views and preserve input and action feedback ([395ed49](https://github.com/matt-riley/mjrwtf/commit/395ed49d76e3cd756b7af904ab3d46e65e5d52fa))
* **tui:** fit terminal views and preserve input and action feedback ([1f9e93b](https://github.com/matt-riley/mjrwtf/commit/1f9e93bf4c632fec96d7a3267dedf892117c8cf4))
* **web:** preserve create results and serve accessible pages offline ([e87bc7f](https://github.com/matt-riley/mjrwtf/commit/e87bc7fe5896f521de26759eb4ffa6165ffee896))
* **web:** preserve create results and serve accessible pages offline ([9df2a8a](https://github.com/matt-riley/mjrwtf/commit/9df2a8a3fa7559b3265546b2d0de1f842abcba78))

## [0.11.16](https://github.com/matt-riley/mjrwtf/compare/mjrwtf-v0.11.15...mjrwtf-v0.11.16) (2026-12-30)

### Security and upgrade guidance

* If you shared logs from an earlier version, replace the Discord webhook, update `DISCORD_WEBHOOK_URL` and restart the server. Delivery errors now omit webhook secrets.
* Replace the old sample authentication token before upgrading. Dashboard sessions expire 24 hours after login. Logout now requires POST.
* Tailscale creation uses the dashboard identity. Tailscale disables CORS. Session and Tailscale API clients must send `Content-Type: application/json` when creating links.
* Rate limits use the direct peer IP. Clients behind a reverse proxy share a budget. Form submissions share a separate limit of 10 per minute.
* Background checks connect directly and block non-public destinations. Wayback lookups now require explicit opt-in and skip URLs with credentials, queries or fragments. Check existing settings if you copied an earlier example.
* This release also limits stored click headers and metric labels, filters terminal control characters and protects dashboard data after logout.

### Bug Fixes

* **security:** protect authenticated routes and bound untrusted inputs ([#799](https://github.com/matt-riley/mjrwtf/issues/799)) ([8a451c3](https://github.com/matt-riley/mjrwtf/commit/8a451c36eb6387bbc2002e340f540328fd4db8e1)), closes [#732](https://github.com/matt-riley/mjrwtf/issues/732)

## [0.11.15](https://github.com/matt-riley/mjrwtf/compare/mjrwtf-v0.11.14...mjrwtf-v0.11.15) (2026-12-30)


### Bug Fixes

* **docs:** update css-what to 8.1.0 across the SVG toolchain ([#730](https://github.com/matt-riley/mjrwtf/issues/730)) ([e900d2c](https://github.com/matt-riley/mjrwtf/commit/e900d2cac8f2e8737b2668eb088981dabe078802))

## [0.11.14](https://github.com/matt-riley/mjrwtf/compare/mjrwtf-v0.11.13...mjrwtf-v0.11.14) (2026-12-30)


### Bug Fixes

* **analytics:** describe denied read access in the forbidden response ([#708](https://github.com/matt-riley/mjrwtf/issues/708)) ([820eccc](https://github.com/matt-riley/mjrwtf/commit/820eccc661535428a6fd59bb94a9baddb086263e)), closes [#631](https://github.com/matt-riley/mjrwtf/issues/631)
* **dashboard:** announce clipboard completion on the correct row and guard stale feedback ([#727](https://github.com/matt-riley/mjrwtf/issues/727)) ([2ba052f](https://github.com/matt-riley/mjrwtf/commit/2ba052f35b6a24f613206a3bab51a2ae97a21d5d)), closes [#653](https://github.com/matt-riley/mjrwtf/issues/653)
* **dashboard:** contain modal focus and restore it after cancellation or deletion ([#726](https://github.com/matt-riley/mjrwtf/issues/726)) ([5d15bd2](https://github.com/matt-riley/mjrwtf/commit/5d15bd23d7001c0ceae320078626cc53ee974d0a)), closes [#651](https://github.com/matt-riley/mjrwtf/issues/651)
* **dashboard:** direct desktop and mobile API navigation to the documentation ([#728](https://github.com/matt-riley/mjrwtf/issues/728)) ([aa9894a](https://github.com/matt-riley/mjrwtf/commit/aa9894ab23acc3bdbdfcf13c5e1a1f6333954a5c)), closes [#683](https://github.com/matt-riley/mjrwtf/issues/683)
* **dashboard:** redirect stale offsets to the last populated page ([#725](https://github.com/matt-riley/mjrwtf/issues/725)) ([f48c2b4](https://github.com/matt-riley/mjrwtf/commit/f48c2b4147d9bef2a7bf17d623a7643a89d040b0)), closes [#650](https://github.com/matt-riley/mjrwtf/issues/650)
* **deploy:** document and exercise release image recovery ([#700](https://github.com/matt-riley/mjrwtf/issues/700)) ([1ceb79d](https://github.com/matt-riley/mjrwtf/commit/1ceb79dc38557b3e991eb1d22b572e35bf754cbf)), closes [#677](https://github.com/matt-riley/mjrwtf/issues/677)
* **deploy:** forward documented server settings through Compose ([#691](https://github.com/matt-riley/mjrwtf/issues/691)) ([cf7e24c](https://github.com/matt-riley/mjrwtf/commit/cf7e24c140536625bf8f06fe33b7230579063a85)), closes [#675](https://github.com/matt-riley/mjrwtf/issues/675)
* **docker:** forward database and background worker tuning ([#690](https://github.com/matt-riley/mjrwtf/issues/690)) ([c9b9d59](https://github.com/matt-riley/mjrwtf/commit/c9b9d592be2a7169f7431d7464be54e48e33f632)), closes [#662](https://github.com/matt-riley/mjrwtf/issues/662)
* **docker:** preserve unset credentials in Compose ([#689](https://github.com/matt-riley/mjrwtf/issues/689)) ([826a6c4](https://github.com/matt-riley/mjrwtf/commit/826a6c4861262580b9a25a67c9221a72960bf526)), closes [#629](https://github.com/matt-riley/mjrwtf/issues/629)
* **docker:** probe the runtime server port ([#699](https://github.com/matt-riley/mjrwtf/issues/699)) ([135e521](https://github.com/matt-riley/mjrwtf/commit/135e52133042995b8688abe4c5d6125718f224df)), closes [#634](https://github.com/matt-riley/mjrwtf/issues/634)
* **docker:** run migrations only for server startup ([#698](https://github.com/matt-riley/mjrwtf/issues/698)) ([487fbb9](https://github.com/matt-riley/mjrwtf/commit/487fbb9ab12825e7b802709ef30954e2d7245a10)), closes [#633](https://github.com/matt-riley/mjrwtf/issues/633)
* **http:** support HEAD probes without recording clicks ([#723](https://github.com/matt-riley/mjrwtf/issues/723)) ([3d6cc8d](https://github.com/matt-riley/mjrwtf/commit/3d6cc8d40541d398a12610a744a668b0aeb3328b)), closes [#680](https://github.com/matt-riley/mjrwtf/issues/680)
* **migrate:** respect custom directory when creating migrations ([#706](https://github.com/matt-riley/mjrwtf/issues/706)) ([25e3ef7](https://github.com/matt-riley/mjrwtf/commit/25e3ef74c406fe7227c1ea4b86c87b2bc38440f0)), closes [#635](https://github.com/matt-riley/mjrwtf/issues/635)
* **redirect:** preserve confirmed gone status through transient failures ([#709](https://github.com/matt-riley/mjrwtf/issues/709)) ([229f9fe](https://github.com/matt-riley/mjrwtf/commit/229f9fe0bec8cdbb56b3e4558c151c7509b83856)), closes [#658](https://github.com/matt-riley/mjrwtf/issues/658)
* **server:** isolate admin access on a tsnet listener ([#722](https://github.com/matt-riley/mjrwtf/issues/722)) ([a314981](https://github.com/matt-riley/mjrwtf/commit/a314981d19114284414d20b55db680d22f3c6a8c)), closes [#676](https://github.com/matt-riley/mjrwtf/issues/676)
* **tui:** commit page offsets after loading and refill deleted rows ([#713](https://github.com/matt-riley/mjrwtf/issues/713)) ([9cee280](https://github.com/matt-riley/mjrwtf/commit/9cee280fbddc0a6f236987069fb752ce86384941)), closes [#645](https://github.com/matt-riley/mjrwtf/issues/645)
* **tui:** display a retry panel when the initial list request fails ([#714](https://github.com/matt-riley/mjrwtf/issues/714)) ([af92097](https://github.com/matt-riley/mjrwtf/commit/af92097d7d3831bf7e8ca80b2e448bff79e16858)), closes [#681](https://github.com/matt-riley/mjrwtf/issues/681)
* **tui:** keep the selected URL inside the terminal viewport ([#712](https://github.com/matt-riley/mjrwtf/issues/712)) ([4b20fc4](https://github.com/matt-riley/mjrwtf/commit/4b20fc44e3980f54d1fa3209b9df2cd0484c8954)), closes [#649](https://github.com/matt-riley/mjrwtf/issues/649)
* **tui:** preserve fractional seconds in analytics requests and range displays ([#717](https://github.com/matt-riley/mjrwtf/issues/717)) ([1d066e8](https://github.com/matt-riley/mjrwtf/commit/1d066e81e137bc67eb3f4a5171d0a02eddd8ede9)), closes [#647](https://github.com/matt-riley/mjrwtf/issues/647)
* **tui:** preserve the applied analytics range after an invalid edit ([#716](https://github.com/matt-riley/mjrwtf/issues/716)) ([9e4f417](https://github.com/matt-riley/mjrwtf/commit/9e4f417fa2585b238a739a4b30e47e708a761640)), closes [#646](https://github.com/matt-riley/mjrwtf/issues/646)
* **tui:** render browse table borders without nested boxes ([#711](https://github.com/matt-riley/mjrwtf/issues/711)) ([6531c1d](https://github.com/matt-riley/mjrwtf/commit/6531c1dc01912ca6ff0169d4a6ec5d1f3b20e0b6)), closes [#674](https://github.com/matt-riley/mjrwtf/issues/674)
* **tui:** retain the focused create form after request failures ([#715](https://github.com/matt-riley/mjrwtf/issues/715)) ([3e8af8c](https://github.com/matt-riley/mjrwtf/commit/3e8af8cf6f89bebc6f7f0bfd4501ff0a05b4d03a)), closes [#682](https://github.com/matt-riley/mjrwtf/issues/682)

## [0.11.13](https://github.com/matt-riley/mjrwtf/compare/mjrwtf-v0.11.12...mjrwtf-v0.11.13) (2026-12-30)


### Bug Fixes

* **analytics:** compare click ranges by UTC instant ([#643](https://github.com/matt-riley/mjrwtf/issues/643)) ([4eb7742](https://github.com/matt-riley/mjrwtf/commit/4eb77427d6b666f134c3d3fecc938dcea31410db))
* **analytics:** populate redirect countries from GeoIP ([#663](https://github.com/matt-riley/mjrwtf/issues/663)) ([1a6b5c1](https://github.com/matt-riley/mjrwtf/commit/1a6b5c1289b2df0e5e704f914a04fbd7cab1c384))
* **analytics:** read totals and breakdowns in one snapshot ([#665](https://github.com/matt-riley/mjrwtf/issues/665)) ([f3a2c5c](https://github.com/matt-riley/mjrwtf/commit/f3a2c5cfa1e07574ec44bbc8b1ad3667cac378dd))
* **compose:** forward the public short link origin ([#640](https://github.com/matt-riley/mjrwtf/issues/640)) ([4ec4513](https://github.com/matt-riley/mjrwtf/commit/4ec4513660cffed7700d26c96e8c632aec6e9c9b))
* **dashboard:** clarify the scope of paginated click summaries ([#671](https://github.com/matt-riley/mjrwtf/issues/671)) ([9566a21](https://github.com/matt-riley/mjrwtf/commit/9566a21fe34e2e261ef34c7ac15fd30b7ff477e6))
* **dashboard:** copy the canonical public short URL ([#648](https://github.com/matt-riley/mjrwtf/issues/648)) ([36f6ae2](https://github.com/matt-riley/mjrwtf/commit/36f6ae27a71f77472a8916493ff35fc073df22d9))
* **dashboard:** delete the confirmed link and refresh totals ([#639](https://github.com/matt-riley/mjrwtf/issues/639)) ([b015e00](https://github.com/matt-riley/mjrwtf/commit/b015e00295ccfee6011b48a5b2c87dd2c3459b54))
* **database:** apply DB_TIMEOUT to URL status operations ([#678](https://github.com/matt-riley/mjrwtf/issues/678)) ([1abcadf](https://github.com/matt-riley/mjrwtf/commit/1abcadfb8a91782eb57a56a0f70e0190edc148ef))
* **database:** enforce SQLite foreign keys on every connection ([#638](https://github.com/matt-riley/mjrwtf/issues/638)) ([9da9d40](https://github.com/matt-riley/mjrwtf/commit/9da9d40272372fdcdd33d25beb61a84cbac5bc47))
* **deps:** update weekly minor and pin updates ([#593](https://github.com/matt-riley/mjrwtf/issues/593)) ([357dfb2](https://github.com/matt-riley/mjrwtf/commit/357dfb27473afeab0cee036222f1ad21b5492fa1))
* **e2e:** pass migration arguments directly on clean checkouts ([#661](https://github.com/matt-riley/mjrwtf/issues/661)) ([df8a491](https://github.com/matt-riley/mjrwtf/commit/df8a491767eca7462594b4894e3296bb04f0d369))
* **http:** observe recovered responses in metrics and logs ([#687](https://github.com/matt-riley/mjrwtf/issues/687)) ([0997533](https://github.com/matt-riley/mjrwtf/commit/0997533c8eca9f43f36382c11c1585c303d35f3c))
* **metrics:** report persisted URL counts and successful redirects ([#686](https://github.com/matt-riley/mjrwtf/issues/686)) ([59584b9](https://github.com/matt-riley/mjrwtf/commit/59584b9d1301a4e38c514684a97f181797f21b47))
* **openapi:** document actual redirect and throttle responses ([#679](https://github.com/matt-riley/mjrwtf/issues/679)) ([3ee741b](https://github.com/matt-riley/mjrwtf/commit/3ee741beaf389690f4ae7d6bbbad878a4d086ca6))
* **release:** publish and verify assets directly from the release tag ([#667](https://github.com/matt-riley/mjrwtf/issues/667)) ([14e0d19](https://github.com/matt-riley/mjrwtf/commit/14e0d19c22c0c31330ed28247e4579071c63e9cc))
* **server:** drain redirects before stopping click workers ([#642](https://github.com/matt-riley/mjrwtf/issues/642)) ([ad29d9e](https://github.com/matt-riley/mjrwtf/commit/ad29d9e102b4fe9e305900c938905bf25ed90226))
* **tui:** ignore stale responses and preserve active editors ([#644](https://github.com/matt-riley/mjrwtf/issues/644)) ([66ac13b](https://github.com/matt-riley/mjrwtf/commit/66ac13b886887ac1d1c70d1572f4e01f26c0d387))
* **tui:** keep dispatched mutations pending until completion ([#630](https://github.com/matt-riley/mjrwtf/issues/630)) ([42a61f6](https://github.com/matt-riley/mjrwtf/commit/42a61f6e3a6c4ede8e72592eacc71b0ab121d1e3))
* **tui:** route paste events to the active editor ([#652](https://github.com/matt-riley/mjrwtf/issues/652)) ([da85537](https://github.com/matt-riley/mjrwtf/commit/da85537c25fc268c8729e7aac3c83747d6915f50))
* **tui:** scope browsing shortcuts to browsing mode ([#628](https://github.com/matt-riley/mjrwtf/issues/628)) ([e579a42](https://github.com/matt-riley/mjrwtf/commit/e579a425884c1b7abb5e16ffe0ea76c18ec69b7e))
* **url:** retry insert conflicts and skip reserved routes ([#669](https://github.com/matt-riley/mjrwtf/issues/669)) ([e7fecfc](https://github.com/matt-riley/mjrwtf/commit/e7fecfc066bd5814c7b3dc6e0c71d64e935c983c))
* **urls:** batch click counts and propagate query failures ([#672](https://github.com/matt-riley/mjrwtf/issues/672)) ([6ca11eb](https://github.com/matt-riley/mjrwtf/commit/6ca11eb90f3ea036884a374f0b8dea4a8651e69f))
* **url:** validate hostname and explicit port before storage ([#641](https://github.com/matt-riley/mjrwtf/issues/641)) ([ab90230](https://github.com/matt-riley/mjrwtf/commit/ab902306b0a20dfec163d8d2a12f5b5510971eff))

## [0.11.12](https://github.com/matt-riley/mjrwtf/compare/mjrwtf-v0.11.11...mjrwtf-v0.11.12) (2026-12-30)


### Bug Fixes

* **deps:** bump Go to 1.27.5 for stdlib vulnerabilities ([#590](https://github.com/matt-riley/mjrwtf/issues/590)) ([bea55b9](https://github.com/matt-riley/mjrwtf/commit/bea55b97fc87ad2ac2254fcf799663f89756255b))
* **deps:** bump golang.org/x/net to v0.64.0 for GO-2026-7051 ([#591](https://github.com/matt-riley/mjrwtf/issues/591)) ([65877a4](https://github.com/matt-riley/mjrwtf/commit/65877a471946fcabcf638159d400113e3e19eba0))
* **deps:** override domutils to &gt;=4.1.0 ([#597](https://github.com/matt-riley/mjrwtf/issues/597)) ([3647d53](https://github.com/matt-riley/mjrwtf/commit/3647d5368ce2c164c12e264c40eecea48173d49f))
* **deps:** update module charm.land/bubbles/v2 to v2.2.2 ([dd4f194](https://github.com/matt-riley/mjrwtf/commit/dd4f1946ea60343f4e7790f5ebf01acd67a9ecbc))
* **deps:** update module tailscale.com to v1.106.7 ([aff5aaa](https://github.com/matt-riley/mjrwtf/commit/aff5aaa3b9adc17e12af741a89b2b5876b73635e))
* **deps:** update module tailscale.com to v1.106.8 ([cbc82c2](https://github.com/matt-riley/mjrwtf/commit/cbc82c2c73263f5fe2f132ecacf1e398fc6cd2dc))
* **deps:** update weekly minor and pin updates ([#574](https://github.com/matt-riley/mjrwtf/issues/574)) ([8970d05](https://github.com/matt-riley/mjrwtf/commit/8970d052b2a3897a84dace809e0d45b17630aa93))
* **deps:** update weekly patch and digest updates ([a2b808b](https://github.com/matt-riley/mjrwtf/commit/a2b808bd711ab933cce3c2093a49eb6f5b0a925e))
* **deps:** update weekly patch and digest updates ([76def6b](https://github.com/matt-riley/mjrwtf/commit/76def6b4a9184806ed89cea4810fba6cf7dbdbc7))
* **deps:** update weekly patch and digest updates ([cf15b9a](https://github.com/matt-riley/mjrwtf/commit/cf15b9ac4e5fbbb6f4c430b8b9362b9aa733c1cd))
* **deps:** update weekly patch and digest updates ([f6f9102](https://github.com/matt-riley/mjrwtf/commit/f6f91027139899cad7a75302970519bc36a093e9))
* **deps:** update weekly patch and digest updates ([ede06f4](https://github.com/matt-riley/mjrwtf/commit/ede06f4f77dab88538371dfe6e916586e1bef119))
* **deps:** update weekly patch and digest updates ([e77ea5e](https://github.com/matt-riley/mjrwtf/commit/e77ea5ee50269c4e894c7ea6e2b5203ad98fcb35))
* **deps:** update weekly patch and digest updates ([ec82f52](https://github.com/matt-riley/mjrwtf/commit/ec82f52fe42d3f21cb44b95730f69740b0084a74))

## [0.11.11](https://github.com/matt-riley/mjrwtf/compare/mjrwtf-v0.11.10...mjrwtf-v0.11.11) (2026-11-05)


### Bug Fixes

* **deps:** update module github.com/a-h/templ to v0.3.1100 ([#564](https://github.com/matt-riley/mjrwtf/issues/564)) ([801ef58](https://github.com/matt-riley/mjrwtf/commit/801ef58df7e4a3f4987591ae8e407af0516e30c4))
* **deps:** update module tailscale.com to v1.104.4 ([4ee9866](https://github.com/matt-riley/mjrwtf/commit/4ee9866d7d81e7f3516549cdceb9b66d42fd45a0))
* **deps:** update weekly patch and digest updates ([5c489c4](https://github.com/matt-riley/mjrwtf/commit/5c489c48024ed2b4377d90bec67f2f54f79b4fae))

## [0.11.10](https://github.com/matt-riley/mjrwtf/compare/mjrwtf-v0.11.9...mjrwtf-v0.11.10) (2026-10-22)


### Bug Fixes

* **deps:** update dependency @astrojs/starlight to ^0.42.0 ([876f338](https://github.com/matt-riley/mjrwtf/commit/876f33804fdc907b9211173b4bece82dc31c6e9f))
* **deps:** update module charm.land/bubbles/v2 to v2.2.1 ([1af53e6](https://github.com/matt-riley/mjrwtf/commit/1af53e6139b8fe74768a3d63d36601d52130d74e))
* **deps:** update module charm.land/bubbletea/v2 to v2.0.10 ([21b8858](https://github.com/matt-riley/mjrwtf/commit/21b8858ba7fbe151a04bb87ef8d7c68d180c13a2))
* **deps:** update module charm.land/bubbletea/v2 to v2.0.9 ([3069534](https://github.com/matt-riley/mjrwtf/commit/30695341412291cda0c11a616eaf08b6c8a2d0d7))
* **deps:** update module charm.land/bubbletea/v2 to v2.1.0 ([5b52b64](https://github.com/matt-riley/mjrwtf/commit/5b52b6429173e03c488bebef6e8a4dd17207be1e))
* **deps:** update module charm.land/lipgloss/v2 to v2.0.6 ([e8c4f65](https://github.com/matt-riley/mjrwtf/commit/e8c4f653d9b89ca366fc9aaf2899c8e5513a8604))
* **deps:** update module github.com/a-h/templ to v0.3.1070 ([c5b98c4](https://github.com/matt-riley/mjrwtf/commit/c5b98c44996ab8b5daaa167862c56065ac41c8db))
* **deps:** update module github.com/go-chi/chi/v5 to v5.3.2 ([36122ae](https://github.com/matt-riley/mjrwtf/commit/36122ae663c305dacf393d4305f95deff1ee4a07))
* **deps:** update module github.com/go-chi/chi/v5 to v5.4.0 ([48976c4](https://github.com/matt-riley/mjrwtf/commit/48976c4ff6ab073f56761dc5e302cc5af88a8d62))
* **deps:** update module github.com/go-chi/chi/v5 to v5.5.0 ([0bac82e](https://github.com/matt-riley/mjrwtf/commit/0bac82e0544dd24d76181ecc0857d555dcd2a97f))
* **deps:** update module github.com/mattn/go-sqlite3 to v1.14.49 ([73b2c8f](https://github.com/matt-riley/mjrwtf/commit/73b2c8f48d418f42b3c8cd8463307b3c6589ff14))
* **deps:** update module github.com/mattn/go-sqlite3 to v1.14.50 ([99e9954](https://github.com/matt-riley/mjrwtf/commit/99e995483fb94f84928c6915999b8ced1c499ae0))
* **deps:** update module github.com/mattn/go-sqlite3 to v1.14.52 ([69329e6](https://github.com/matt-riley/mjrwtf/commit/69329e659018c750ece2bb9b76ba31dd89691aa3))
* **deps:** update module github.com/oschwald/geoip2-golang/v2 to v2.3.0 ([677ca8c](https://github.com/matt-riley/mjrwtf/commit/677ca8ca5f47619219797ddde90ffece1f37a8d6))
* **deps:** update module github.com/oschwald/geoip2-golang/v2 to v2.4.0 ([cf82f17](https://github.com/matt-riley/mjrwtf/commit/cf82f17db894b982756a536fba1071058face2a7))
* **deps:** update module github.com/oschwald/geoip2-golang/v2 to v2.5.0 ([0bdb79d](https://github.com/matt-riley/mjrwtf/commit/0bdb79da739ee57f7a02e45d95181e4c4f7533db))
* **deps:** update module github.com/pressly/goose/v3 to v3.27.3 ([debe1ec](https://github.com/matt-riley/mjrwtf/commit/debe1ec3e4b7f98828dbd4a2e825e137d358ff30))
* **deps:** update module github.com/pressly/goose/v3 to v3.28.0 ([70519ef](https://github.com/matt-riley/mjrwtf/commit/70519efa8580d2edd7ae82e60162820c048b1b72))
* **deps:** update module github.com/pressly/goose/v3 to v3.29.0 ([df78bab](https://github.com/matt-riley/mjrwtf/commit/df78bab0098d93302dd6c1e92e66d62d0d58d46a))
* **deps:** update module github.com/prometheus/client_golang to v1.24.0 ([9ccfb20](https://github.com/matt-riley/mjrwtf/commit/9ccfb20bf239b2bd1d62303f6082114c69d8f8ad))
* **deps:** update module github.com/prometheus/client_golang to v1.24.1 ([6090435](https://github.com/matt-riley/mjrwtf/commit/609043580bcdd34fea145d148764dbd4d5878d58))
* **deps:** update module github.com/prometheus/client_golang to v1.25.0 ([bcd8ae8](https://github.com/matt-riley/mjrwtf/commit/bcd8ae8708bdb64ca96feb221e4e120de4709c82))
* **deps:** update module github.com/stretchr/testify to v1.12.0 ([e981ea3](https://github.com/matt-riley/mjrwtf/commit/e981ea343cf8fc6e28d382570cfc885f0123f6ef))
* **deps:** update module github.com/stretchr/testify to v1.12.1 ([bdd25d7](https://github.com/matt-riley/mjrwtf/commit/bdd25d7a3a79040df3e214608437cfda9ec2c77f))
* **deps:** update module golang.org/x/time to v0.16.0 ([8b38728](https://github.com/matt-riley/mjrwtf/commit/8b38728e8604a78994da9bac8fe2b5bd38fbbacf))
* **deps:** update module tailscale.com to v1.102.0 ([eb2249d](https://github.com/matt-riley/mjrwtf/commit/eb2249d26a2b489e6b0f92e22d40df7c6de6fba0))
* **deps:** update module tailscale.com to v1.102.1 ([a632f22](https://github.com/matt-riley/mjrwtf/commit/a632f22738e50a9b272fd0e83e65e718164680bf))
* **deps:** update module tailscale.com to v1.102.2 ([041dc90](https://github.com/matt-riley/mjrwtf/commit/041dc906a99f701e32508032a05bfaa71edc9a7d))
* **deps:** update module tailscale.com to v1.102.3 ([803c2cd](https://github.com/matt-riley/mjrwtf/commit/803c2cd0aae85021f4f1595fb5a3138a3206481f))
* **deps:** update module tailscale.com to v1.102.4 ([d83eeca](https://github.com/matt-riley/mjrwtf/commit/d83eeca00d640c02ce0ee08169fc282c19af9b77))
* **deps:** update module tailscale.com to v1.102.5 ([f60a63f](https://github.com/matt-riley/mjrwtf/commit/f60a63fefcdb68f889d03ff1b9334e7655e781f4))
* **deps:** update module tailscale.com to v1.104.0 ([fcb9850](https://github.com/matt-riley/mjrwtf/commit/fcb985098e898d8b33aa04ba2d67ebc5e52a456f))
* **deps:** update module tailscale.com to v1.104.1 ([cede9d1](https://github.com/matt-riley/mjrwtf/commit/cede9d12970e9330de87d76eac93ef4e26c64ce4))
* **deps:** update module tailscale.com to v1.104.2 ([#555](https://github.com/matt-riley/mjrwtf/issues/555)) ([f360d32](https://github.com/matt-riley/mjrwtf/commit/f360d32d907592912072d1524680a23ecba0e27b))

## [0.11.9](https://github.com/matt-riley/mjrwtf/compare/mjrwtf-v0.11.8...mjrwtf-v0.11.9) (2026-07-16)


### Bug Fixes

* **deps:** update module github.com/mattn/go-sqlite3 to v1.14.48 ([5291fbe](https://github.com/matt-riley/mjrwtf/commit/5291fbe50fd3054ce42724340ba70c5ae008e9d1))

## [0.11.8](https://github.com/matt-riley/mjrwtf/compare/mjrwtf-v0.11.7...mjrwtf-v0.11.8) (2026-07-08)


### Bug Fixes

* **deps:** update module charm.land/bubbles/v2 to v2.1.1 ([c51bd24](https://github.com/matt-riley/mjrwtf/commit/c51bd24cf7b4df93f8c4543ebf0436a74f6a0f09))
* **deps:** update module charm.land/bubbletea/v2 to v2.0.8 ([51c6a9c](https://github.com/matt-riley/mjrwtf/commit/51c6a9cd9d1aa0cc12b982184bfcd99ed7dfca3b))
* **deps:** update module charm.land/lipgloss/v2 to v2.0.5 ([d44ef03](https://github.com/matt-riley/mjrwtf/commit/d44ef03cd429c5a81573007610f6c631db30f746))

## [0.11.7](https://github.com/matt-riley/mjrwtf/compare/mjrwtf-v0.11.6...mjrwtf-v0.11.7) (2026-07-02)


### Bug Fixes

* **deps:** update module github.com/pressly/goose/v3 to v3.27.2 ([#411](https://github.com/matt-riley/mjrwtf/issues/411)) ([a0989ef](https://github.com/matt-riley/mjrwtf/commit/a0989efe6a2091114a27bc44baae77f0646bb1ea))

## [0.11.6](https://github.com/matt-riley/mjrwtf/compare/mjrwtf-v0.11.5...mjrwtf-v0.11.6) (2026-06-28)


### Bug Fixes

* port to Universal CI + add mise.toml ([#405](https://github.com/matt-riley/mjrwtf/issues/405)) ([ab9930b](https://github.com/matt-riley/mjrwtf/commit/ab9930bd29317f8bbec3cf78ac1101ac93c44a5c))

## [0.11.5](https://github.com/matt-riley/mjrwtf/compare/mjrwtf-v0.11.4...mjrwtf-v0.11.5) (2026-06-26)


### Bug Fixes

* **deps:** update dependency astro to v7 ([dd0a675](https://github.com/matt-riley/mjrwtf/commit/dd0a6759fba1decc9d46e262606a81b48172e50a))
* **deps:** update dependency astro to v7 ([7ec63f4](https://github.com/matt-riley/mjrwtf/commit/7ec63f40ecadef5e78abc769498807563ec89a8e))

## [0.11.4](https://github.com/matt-riley/mjrwtf/compare/mjrwtf-v0.11.3...mjrwtf-v0.11.4) (2026-06-25)


### Bug Fixes

* **deps:** update dependency @astrojs/starlight to ^0.40.0 ([f5d4839](https://github.com/matt-riley/mjrwtf/commit/f5d483915db0c24de56a93fb66ff15485d19bd06))
* **deps:** update dependency sharp to ^0.35.0 ([05ead61](https://github.com/matt-riley/mjrwtf/commit/05ead616b23b8c9da08da5640e6c1c87840e788c))
* **deps:** update dependency sharp to ^0.35.0 ([4f37b9e](https://github.com/matt-riley/mjrwtf/commit/4f37b9eeec3d5b8c89288773f80de1cba869270d))
* **deps:** update module charm.land/bubbletea/v2 to v2.0.7 ([2addc0e](https://github.com/matt-riley/mjrwtf/commit/2addc0e45a6f2a9718be96e684f2b44ee3f583af))
* **deps:** update module charm.land/lipgloss/v2 to v2.0.4 ([1eee2d5](https://github.com/matt-riley/mjrwtf/commit/1eee2d54f1c21c32d21e97ad31a9138881011a63))
* **deps:** update module github.com/mattn/go-sqlite3 to v1.14.45 ([f4f72e9](https://github.com/matt-riley/mjrwtf/commit/f4f72e9eb5c1b2886c81ae73812f1caeec1bb110))
* **deps:** update module github.com/mattn/go-sqlite3 to v1.14.46 ([e2a2f86](https://github.com/matt-riley/mjrwtf/commit/e2a2f867edec2ebfb7ddad1543b89f06012ad10b))
* **deps:** update module github.com/mattn/go-sqlite3 to v1.14.47 ([beb6de2](https://github.com/matt-riley/mjrwtf/commit/beb6de20d3b95a756f58855475b177b74a38f1b0))
* **deps:** update module github.com/oschwald/geoip2-golang/v2 to v2.2.0 ([ef810a3](https://github.com/matt-riley/mjrwtf/commit/ef810a38b1282a48d3c3a526670d9a0c1d4232a0))
* **deps:** update module github.com/pelletier/go-toml/v2 to v2.4.0 ([c69fd4a](https://github.com/matt-riley/mjrwtf/commit/c69fd4aee8805228869b8cd35356644a68e87283))
* **deps:** update module github.com/pelletier/go-toml/v2 to v2.4.1 ([dfc1dad](https://github.com/matt-riley/mjrwtf/commit/dfc1dad12aa39fb187a47356c22c7cea917450ed))
* **deps:** update module github.com/pelletier/go-toml/v2 to v2.4.2 ([17d7d56](https://github.com/matt-riley/mjrwtf/commit/17d7d562ae10b0b449f21c4c30af8d56010c2e8a))
* **deps:** update module github.com/rs/zerolog to v1.35.1 ([23a8569](https://github.com/matt-riley/mjrwtf/commit/23a8569edf2107918baeb4b889e4d33b0f5cbcf6))
* **deps:** update module github.com/rs/zerolog to v1.35.1 ([10e8d5e](https://github.com/matt-riley/mjrwtf/commit/10e8d5efeebb3dfd6dd001c1e8f527cd448cb2df))
* **deps:** update module golang.org/x/time to v0.15.0 ([1a2fe7e](https://github.com/matt-riley/mjrwtf/commit/1a2fe7ecefc10eee73659b1bb3c773dfa9dfcbfe))
* **deps:** update module golang.org/x/time to v0.15.0 ([3afbed6](https://github.com/matt-riley/mjrwtf/commit/3afbed658bd819dcf244b0b764624a58ae72864a))
* **deps:** update module tailscale.com to v1.100.0 ([6a01ac8](https://github.com/matt-riley/mjrwtf/commit/6a01ac8cc6bf6d771275f027d155e48ffd5f92f7))
* **deps:** update module tailscale.com to v1.98.3 ([1483c0e](https://github.com/matt-riley/mjrwtf/commit/1483c0ec0eb31fe6a0ab802b1e9eecc83d6b8485))
* **deps:** update module tailscale.com to v1.98.3 ([028f505](https://github.com/matt-riley/mjrwtf/commit/028f50508b261691be2dba92543d737321bf6c99))
* **deps:** update module tailscale.com to v1.98.4 ([eaaa442](https://github.com/matt-riley/mjrwtf/commit/eaaa4424ced99ed1f4fd6373afdfca2a3a9c2c0e))
* **deps:** update module tailscale.com to v1.98.5 ([f256a83](https://github.com/matt-riley/mjrwtf/commit/f256a831d74d5535c867ec4484c05ebb654cf452))

## [0.11.3](https://github.com/matt-riley/mjrwtf/compare/mjrwtf-v0.11.2...mjrwtf-v0.11.3) (2026-05-26)


### Bug Fixes

* **deps:** update module github.com/go-chi/chi/v5 to v5.3.0 ([9209b1f](https://github.com/matt-riley/mjrwtf/commit/9209b1fb176d891cafdb33c8a75e2b8a0aa3ee90))
* **deps:** update module github.com/mattn/go-sqlite3 to v1.14.44 ([5795f5f](https://github.com/matt-riley/mjrwtf/commit/5795f5f9c8ffeb66c9e063513d8d34725a1cdd6c))
* **deps:** update module github.com/mattn/go-sqlite3 to v1.14.44 ([3113d40](https://github.com/matt-riley/mjrwtf/commit/3113d4063d89e92d71cf9f6ce45d9c8f30d45376))
* **deps:** update module github.com/pelletier/go-toml/v2 to v2.3.1 ([fd8b43b](https://github.com/matt-riley/mjrwtf/commit/fd8b43bdbc23ececbd5e28fbedf441a35cf003b9))
* **deps:** update module github.com/pelletier/go-toml/v2 to v2.3.1 ([2181e7a](https://github.com/matt-riley/mjrwtf/commit/2181e7a4d386711596852c5a3289c7872cc5127f))
* **deps:** update module github.com/pressly/goose/v3 to v3.27.1 ([4316b9a](https://github.com/matt-riley/mjrwtf/commit/4316b9ae013ba3e403ae9761842fd21640174a0a))

## [0.11.2](https://github.com/matt-riley/mjrwtf/compare/mjrwtf-v0.11.1...mjrwtf-v0.11.2) (2026-05-22)


### Bug Fixes

* **docs-site:** upgrade starlight to v0.39 for Astro v6 compatibility ([091195a](https://github.com/matt-riley/mjrwtf/commit/091195a60ff9daa6aaa64fb9f9dab190862553d6))

## [0.11.1](https://github.com/matt-riley/mjrwtf/compare/mjrwtf-v0.11.0...mjrwtf-v0.11.1) (2026-05-22)


### Bug Fixes

* gofmt formatting in model.go ([3884c31](https://github.com/matt-riley/mjrwtf/commit/3884c3197df2600724488d7b620c420d1372caf5))

## [0.11.0](https://github.com/matt-riley/mjrwtf/compare/mjrwtf-v0.10.5...mjrwtf-v0.11.0) (2026-05-22)


### Features

* migrate TUI to bubbletea/bubbles/lipgloss v2 ([ded8f74](https://github.com/matt-riley/mjrwtf/commit/ded8f74a4946c892b2540c07688f74cf8345c9f6))

## [0.10.5](https://github.com/matt-riley/mjrwtf/compare/mjrwtf-v0.10.4...mjrwtf-v0.10.5) (2026-05-22)


### Bug Fixes

* **deps:** update module github.com/charmbracelet/bubbles to v2 ([2bd4296](https://github.com/matt-riley/mjrwtf/commit/2bd429603dbb60e722fc8f15fc86f7206cc627df))
* **deps:** update module github.com/charmbracelet/bubbles to v2 ([bef0c9b](https://github.com/matt-riley/mjrwtf/commit/bef0c9b527b703556c3a30b522121508cc8ed2d4))
* pin reusable workflow refs to SHA and revert bubbles/bubbletea to v1 ([ad05a44](https://github.com/matt-riley/mjrwtf/commit/ad05a44046ad97fd9ac26641f09a7c5fde45fcef))

## [0.10.4](https://github.com/matt-riley/mjrwtf/compare/mjrwtf-v0.10.3...mjrwtf-v0.10.4) (2026-05-22)


### Bug Fixes

* **deps:** update module github.com/a-h/templ to v0.3.1020 ([1dad9a3](https://github.com/matt-riley/mjrwtf/commit/1dad9a351b1a838ea0c6efb88dd5d150d0989046))
* **deps:** update module github.com/charmbracelet/bubbletea to v2 ([d61fa84](https://github.com/matt-riley/mjrwtf/commit/d61fa847fda1b5db38709aef1afd13026ca4c994))

## [0.10.3](https://github.com/matt-riley/mjrwtf/compare/mjrwtf-v0.10.2...mjrwtf-v0.10.3) (2026-05-22)


### Bug Fixes

* **deps:** update dependency astro to v6 [security] ([#331](https://github.com/matt-riley/mjrwtf/issues/331)) ([f83cab3](https://github.com/matt-riley/mjrwtf/commit/f83cab3db243524d8681e517f1b3cf3f04438557))

## [0.10.2](https://github.com/matt-riley/mjrwtf/compare/mjrwtf-v0.10.1...mjrwtf-v0.10.2) (2026-02-25)


### Bug Fixes

* **deps:** update module github.com/charmbracelet/bubbles to v0.21.1 ([ed1a9e9](https://github.com/matt-riley/mjrwtf/commit/ed1a9e90b3d8b758b8b49231391c34ad511d6006))
* **deps:** update module github.com/charmbracelet/bubbles to v1 ([1a50ffc](https://github.com/matt-riley/mjrwtf/commit/1a50ffc014010e783c4fbb33cc4d7909d7bd3d4e))
* **deps:** update module github.com/go-chi/chi/v5 to v5.2.5 ([48f96c7](https://github.com/matt-riley/mjrwtf/commit/48f96c7d91bbbee6bf3fbb88accb533083502eeb))
* **deps:** update module github.com/mattn/go-sqlite3 to v1.14.34 ([73398cf](https://github.com/matt-riley/mjrwtf/commit/73398cf60dd35b5bf00bf48fecd7132de0921abb))
* **deps:** update module github.com/pressly/goose/v3 to v3.27.0 ([c63123c](https://github.com/matt-riley/mjrwtf/commit/c63123c980a30508b2b1351252ab213588116d25))
* **deps:** update module tailscale.com to v1.94.2 ([582b210](https://github.com/matt-riley/mjrwtf/commit/582b210819ea2becd005a8196165218710055080))

## [0.10.1](https://github.com/matt-riley/mjrwtf/compare/mjrwtf-v0.10.0...mjrwtf-v0.10.1) (2026-01-23)


### Bug Fixes

* **deps:** update module github.com/go-chi/chi/v5 to v5.2.4 ([0d546b7](https://github.com/matt-riley/mjrwtf/commit/0d546b706512ce4629ab67ab94f86a41d853a422))
* **deps:** update module tailscale.com to v1.94.0 ([2dec62a](https://github.com/matt-riley/mjrwtf/commit/2dec62a92eaea7a70a3c96acb781ac25d53d9d4c))
* **deps:** update module tailscale.com to v1.94.1 ([1809c10](https://github.com/matt-riley/mjrwtf/commit/1809c10e7d15996cf402c37d217f5466fd366064))

## [0.10.0](https://github.com/matt-riley/mjrwtf/compare/mjrwtf-v0.9.0...mjrwtf-v0.10.0) (2026-01-13)


### Features

* **config:** add Tailscale configuration fields ([992e242](https://github.com/matt-riley/mjrwtf/commit/992e2426dd51bc9db743e73cdb4dcb95be7e5833))
* **config:** add Tailscale configuration fields ([9a03f3d](https://github.com/matt-riley/mjrwtf/commit/9a03f3d76205ecc9e451e3cf0aecd30a096d29d2))
* **deps:** add Tailscale tsnet and client libraries ([247a0f7](https://github.com/matt-riley/mjrwtf/commit/247a0f7c7fac755064040ea78a4094348f2c6b61))
* **main:** add Tailscale server initialization and shutdown ([daf02c5](https://github.com/matt-riley/mjrwtf/commit/daf02c5e102e2e5d8b914189fb727c5b8e67909d))
* **middleware:** add Tailscale WhoIs authentication middleware ([e02946e](https://github.com/matt-riley/mjrwtf/commit/e02946e52e435298dc9182fff09fc9494ef5c110))
* **server:** add conditional route protection for Tailscale mode ([9486d9b](https://github.com/matt-riley/mjrwtf/commit/9486d9b10a227f280cfcdba749f0ef63a929e6e4))
* **tailscale:** create Tailscale network layer ([ed72ad1](https://github.com/matt-riley/mjrwtf/commit/ed72ad19e11cc871aa9de3b8cca7639c18b17da5))

## [0.9.0](https://github.com/matt-riley/mjrwtf/compare/mjrwtf-v0.8.0...mjrwtf-v0.9.0) (2026-01-02)


### Features

* Add adaptive color support and fix CI workflow ([0bfb9d2](https://github.com/matt-riley/mjrwtf/commit/0bfb9d2951352b0eb3ffd91f393ab7d056aff345))
* Add centralized TUI style infrastructure with Catppuccin Mocha palette ([9683f06](https://github.com/matt-riley/mjrwtf/commit/9683f06e8d4fd80ebb96e5b1c2f63ee0f243f05e))
* **tui:** Apply centralized styles to header, footer, and status bar (issue [#213](https://github.com/matt-riley/mjrwtf/issues/213)) ([1f9466d](https://github.com/matt-riley/mjrwtf/commit/1f9466d12837cbfeb0e295411728d91ca324cacc))
* **tui:** style form and modal views ([#215](https://github.com/matt-riley/mjrwtf/issues/215)) ([45288fc](https://github.com/matt-riley/mjrwtf/commit/45288fce6bfb885e5928cec3f0667d8c79f54b16))


### Bug Fixes

* **tui:** Make status prefix matching case-insensitive ([9820d58](https://github.com/matt-riley/mjrwtf/commit/9820d58f2ae8604cc46c70b9f4cf1aec184ecdf5))
* **tui:** preserve status colors ([4374f76](https://github.com/matt-riley/mjrwtf/commit/4374f76067863f7683d5766b922a82b745f945d9))

## [0.8.0](https://github.com/matt-riley/mjrwtf/compare/mjrwtf-v0.7.0...mjrwtf-v0.8.0) (2026-01-02)


### Features

* Add visual assets infrastructure and TUI demo integration ([6a873c3](https://github.com/matt-riley/mjrwtf/commit/6a873c3e196c8004e95377dbd50329da022f40d2))

## [0.7.0](https://github.com/matt-riley/mjrwtf/compare/mjrwtf-v0.6.0...mjrwtf-v0.7.0) (2026-01-01)


### Features

* **tui:** add Bubble Tea skeleton and config loading ([1668fa6](https://github.com/matt-riley/mjrwtf/commit/1668fa607a1e7375085d159cf94adcc2b335b58a))

## [0.6.0](https://github.com/matt-riley/mjrwtf/compare/mjrwtf-v0.5.1...mjrwtf-v0.6.0) (2026-01-01)


### Features

* **tui:** add internal HTTP client ([31206d0](https://github.com/matt-riley/mjrwtf/commit/31206d09f9358eb178e138272b7c8d39fd758eaf))

## [0.5.1](https://github.com/matt-riley/mjrwtf/compare/mjrwtf-v0.5.0...mjrwtf-v0.5.1) (2026-01-01)


### Bug Fixes

* **deps:** update module github.com/mattn/go-sqlite3 to v1.14.33 ([2415f38](https://github.com/matt-riley/mjrwtf/commit/2415f38e9968e63fa8c1bb7be78ce13b07def87d))

## [0.5.0](https://github.com/matt-riley/mjrwtf/compare/mjrwtf-v0.4.1...mjrwtf-v0.5.0) (2026-01-01)


### Features

* **docker:** add migration binary and entrypoint script to run DB migrations before server start ([b91b9cc](https://github.com/matt-riley/mjrwtf/commit/b91b9cc91dca394b4a3a249c6d06a6dad4ca4e5b))

## [0.4.1](https://github.com/matt-riley/mjrwtf/compare/mjrwtf-v0.4.0...mjrwtf-v0.4.1) (2026-01-01)


### Bug Fixes

* **deps:** update module github.com/a-h/templ to v0.3.977 ([88c4b82](https://github.com/matt-riley/mjrwtf/commit/88c4b820b431897fb6744b5d873d08d2b4b15515))

## [0.4.0](https://github.com/matt-riley/mjrwtf/compare/mjrwtf-v0.3.0...mjrwtf-v0.4.0) (2025-12-31)


### Features

* periodic destination checks + gone interstitial (404/410) ([a8839a8](https://github.com/matt-riley/mjrwtf/commit/a8839a8d991fbfeeefd30cc95b746d360b282f04))
* periodic URL status checks and gone interstitial ([d6b3de4](https://github.com/matt-riley/mjrwtf/commit/d6b3de4a0fc4c77f9d63485cf97e86d6bd302ce8))


### Bug Fixes

* address PR review comments ([ed8d008](https://github.com/matt-riley/mjrwtf/commit/ed8d008a1d6261e68ad5e7aeca040622178963e8))
* address review feedback ([3ff3203](https://github.com/matt-riley/mjrwtf/commit/3ff32034b2fb3f111069213673a452fc641ffd34))

## [0.3.0](https://github.com/matt-riley/mjrwtf/compare/mjrwtf-v0.2.0...mjrwtf-v0.3.0) (2025-12-29)


### Features

* **auth:** support AUTH_TOKENS rotation ([b1c416a](https://github.com/matt-riley/mjrwtf/commit/b1c416a335991c0925314c13cc6762cb794fec82))


### Bug Fixes

* constant-time guard for empty token lists ([62c2e40](https://github.com/matt-riley/mjrwtf/commit/62c2e40bf62e20018041e5953a0d9af87ca51fe9))
* fail closed on empty auth token list ([535f9a7](https://github.com/matt-riley/mjrwtf/commit/535f9a7a1be13521803f741f0567d7e87370f2ec))

## [0.2.0](https://github.com/matt-riley/mjrwtf/compare/mjrwtf-v0.1.0...mjrwtf-v0.2.0) (2025-12-28)


### Features

* Add Prometheus metrics integration ([4642ddb](https://github.com/matt-riley/mjrwtf/commit/4642ddb35f52bab98e8344316f302800c7e08e76))
* add some agent skills ([fdc9475](https://github.com/matt-riley/mjrwtf/commit/fdc9475ffca28ba4710653f4b7860a8e535b9e49))
* implement geolocation service integration ([86bf2e5](https://github.com/matt-riley/mjrwtf/commit/86bf2e5fc65dd7445bcfd35d9259b93e43d98227))
* implement http.Flusher, http.Hijacker, and http.Pusher for metricsResponseWriter ([ec10689](https://github.com/matt-riley/mjrwtf/commit/ec1068973616eb9de3d661343283f6e44e52efa0))
* initial project setup ([c70859a](https://github.com/matt-riley/mjrwtf/commit/c70859a8e26a0c15d1d17d8608b0d406eedc94e8))


### Bug Fixes

* agents ([0665dee](https://github.com/matt-riley/mjrwtf/commit/0665dee18cd721b6874733c1cc888fe66b11b64f))
* **deps:** update module github.com/oschwald/geoip2-golang to v2 ([299ecc0](https://github.com/matt-riley/mjrwtf/commit/299ecc09d5c8969ed732be6ae6713e3e1a351cfb))
* **deps:** update module github.com/oschwald/geoip2-golang to v2 ([380e1e8](https://github.com/matt-riley/mjrwtf/commit/380e1e8485827a7536f4bf378f50599956729a6e))
* **deps:** update module github.com/oschwald/geoip2-golang to v2 ([0749a4a](https://github.com/matt-riley/mjrwtf/commit/0749a4a7efc6b3f2ea52c8f71e841e2ea8b657a6))
* **deps:** update module github.com/oschwald/geoip2-golang to v2 ([3a15014](https://github.com/matt-riley/mjrwtf/commit/3a150140095123a50269643f401637574db45124))
* **deps:** update module github.com/oschwald/geoip2-golang to v2 ([dd0c5ec](https://github.com/matt-riley/mjrwtf/commit/dd0c5ec147a07f5f4f4bf2d50c5eca55faaec9ee))
* **deps:** update module github.com/oschwald/geoip2-golang to v2 ([eb46afa](https://github.com/matt-riley/mjrwtf/commit/eb46afafc02b2fb54ebd93bccbc7bb86ba6a174c))
* **deps:** update module github.com/oschwald/geoip2-golang/v2 to v2.1.0 ([981415c](https://github.com/matt-riley/mjrwtf/commit/981415c7105212153cdc9d923ea1d8a601b4f7eb))

## Changelog

This project’s changelog is generated automatically by Release Please.

- Release PRs update this file based on conventional commits.
- GitHub Releases include attached `server` + `migrate` binaries (and checksums).
