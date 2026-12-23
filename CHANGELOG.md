# Changelog

## [0.3.2](https://github.com/BikaSolution/bikasend/compare/v0.3.1...v0.3.2) (2026-12-23)


### Dependencies

* bump github.com/wailsapp/wails/v2 from 2.17.2 to 2.17.3 in the version-updates group ([#38](https://github.com/BikaSolution/bikasend/issues/38)) ([d286bb0](https://github.com/BikaSolution/bikasend/commit/d286bb06e54e634d028241a5759e2abd169da8e0))

## [0.3.1](https://github.com/BikaSolution/bikasend/compare/v0.3.0...v0.3.1) (2026-12-18)


### Bug fixes

* Go 1.27.5 for GO-2026-7052, and Wails 2.17.2 ([#35](https://github.com/BikaSolution/bikasend/issues/35)) ([8e0a2ca](https://github.com/BikaSolution/bikasend/commit/8e0a2ca355b16aea33e26b142120ba649ac3f996))

## [0.3.0](https://github.com/BikaSolution/bikasend/compare/v0.2.1...v0.3.0) (2026-12-10)


### Features

* **core:** check formats, ranges, counts, oneOf, not and const in responses ([6bf2c45](https://github.com/BikaSolution/bikasend/commit/6bf2c45680ef268662ebd91d75c675a9f2a923bc))
* **core:** save open tabs per folder and build body hints from the schema ([01711e1](https://github.com/BikaSolution/bikasend/commit/01711e198758019ac1d409c98d989b40b0e5ce50))
* **site:** a 12-second demo clip; retake the hero and link preview ([1e73178](https://github.com/BikaSolution/bikasend/commit/1e731783ddaa861be4d98d341c43707d83677f13))
* **site:** a docs page and a /healthz endpoint for uptime checks ([9e7ecff](https://github.com/BikaSolution/bikasend/commit/9e7ecff56dea55b958a8f64a9dbccf882decbd0a))
* **ui:** release signature row in the update dialog; site and docs mention tabs, copy and diff ([f839704](https://github.com/BikaSolution/bikasend/commit/f8397044dc689d0e16091617d3e3a98117c6ce83))
* **ui:** reopen tabs, colour and complete JSON bodies, copy and diff responses ([f050c58](https://github.com/BikaSolution/bikasend/commit/f050c58d179cb28a0b8ad285ca0335ca91ac3aaa))
* **ui:** the 420-partners box runs from the pointer to the window's edge ([b55d323](https://github.com/BikaSolution/bikasend/commit/b55d323e892e465da8a47a0ed5e6a7dc5cecbe2b))
* **update:** signed releases with an offline ed25519 key; read-only CI builds ([39440c3](https://github.com/BikaSolution/bikasend/commit/39440c3a6f58e64b1189cd046c30c9b47332bd5b))


### Bug fixes

* convention review — bounded hint and check work, ErrSaveTabs, limit tests ([628e269](https://github.com/BikaSolution/bikasend/commit/628e2699915d4ca75fb376cf7f68b8d431ebc237))
* read upper-case YAML spec names; site text for v0.3.0 ([#32](https://github.com/BikaSolution/bikasend/issues/32)) ([9346f1f](https://github.com/BikaSolution/bikasend/commit/9346f1f2588daf8edf716070d499c66260807601))
* refuse a plain-text OAuth2 client secret in .bika.json; docs for signed updates ([c5efe90](https://github.com/BikaSolution/bikasend/commit/c5efe9033ddf117bec5f2226443da69db9b38ba4))
* security audit — strict release provenance, no unmasked tab bodies, bounded hints and patterns ([3f17b0d](https://github.com/BikaSolution/bikasend/commit/3f17b0d61e989b263680d2218ce3afd5a57a92d5))
* security re-check — bounded spec examples, key and pattern costs, signer from the tag ([18a0aaf](https://github.com/BikaSolution/bikasend/commit/18a0aafd063427593d7985f6d60a3172f4d51395))
* **site:** review findings on the health check ([cff0334](https://github.com/BikaSolution/bikasend/commit/cff0334c126d39602c881b43fad19807f25d9abc))
* **ui:** the runaway box drops its pointer listener once it leaves the page ([0f91acd](https://github.com/BikaSolution/bikasend/commit/0f91acd72f0dd47ef082e2645f9d6bd96fcc49b2))
* **ui:** the unfilled path param mark is the size of its text ([e9db97d](https://github.com/BikaSolution/bikasend/commit/e9db97d57bf78604d7a2e674f327ee42f956b4ee))


### Performance

* **core:** decode spec files on up to 4 cores ([c5ca165](https://github.com/BikaSolution/bikasend/commit/c5ca165652e8d34533dcdb725de12986bc774f41))


### Build

* add the release signing public key ([#30](https://github.com/BikaSolution/bikasend/issues/30)) ([29058ce](https://github.com/BikaSolution/bikasend/commit/29058ce9ed23e4b71135b9c1fe09b10f67f0af86))
* **deps:** bump cloudflare/cloudflared in /deploy/site ([#23](https://github.com/BikaSolution/bikasend/issues/23)) ([92f5f5a](https://github.com/BikaSolution/bikasend/commit/92f5f5a5ea948a7e1985b2a667cbda085a9fb9ad))
* **deps:** bump github.com/labstack/echo/v4 ([#27](https://github.com/BikaSolution/bikasend/issues/27)) ([1aad9b4](https://github.com/BikaSolution/bikasend/commit/1aad9b4edc7f2841e5125cb7ef31680a3bf2163b))
