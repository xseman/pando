# Changelog

## [0.25.0](https://github.com/xseman/pando/compare/v0.24.1...v0.25.0) (2027-01-02)


### Features

* **android:** drive sessions from a phone over Tailscale ([#96](https://github.com/xseman/pando/issues/96)) ([e56b11b](https://github.com/xseman/pando/commit/e56b11b68e7c8f213357ce321b1855c73052b114))
* **usage:** leave switching profiles to the user ([51b1f24](https://github.com/xseman/pando/commit/51b1f24cc0b76cdfcdbd71445489992232ba4ffd))


### Bug Fixes

* **sessions:** keep the sessions of a locked worktree ([#103](https://github.com/xseman/pando/issues/103)) ([11288c6](https://github.com/xseman/pando/commit/11288c6ad76f9427fa1b243b3e7fe1bf546a6476))
* **sessions:** keep the sessions of a worktree that cannot be deleted ([#102](https://github.com/xseman/pando/issues/102)) ([9b050bc](https://github.com/xseman/pando/commit/9b050bcc181d97e5fc0ab93b842e0dce06d2311b))
* **ui:** answer a box by mouse and give all boxes one spacing ([#100](https://github.com/xseman/pando/issues/100)) ([0d07756](https://github.com/xseman/pando/commit/0d07756a5d370774a124abaca88d5b0b6a628225))
* **ui:** make failed sessions readable and tell worktrees from branches ([#105](https://github.com/xseman/pando/issues/105)) ([9eb50a0](https://github.com/xseman/pando/commit/9eb50a048f11f86d0eb48a72f1b145256edce20a))
* **ui:** press the keys named under a box by mouse ([7d49c99](https://github.com/xseman/pando/commit/7d49c996aa48b41fc3bad9d73536d36918e66349))
* **ui:** write every label in sentence case ([#106](https://github.com/xseman/pando/issues/106)) ([d980083](https://github.com/xseman/pando/commit/d980083d570a1909bf01dedae8922392dbc29ee1))
* **usage:** read claude's limits through its own CLI ([63a5600](https://github.com/xseman/pando/commit/63a5600f06144130a4e18fcb9e499beb463ceecb))
* **usage:** stop offering the key that no longer switches profiles ([b5132af](https://github.com/xseman/pando/commit/b5132af8947ff999f7a101c4124703d03917b9f5))


### Documentation

* add a pull request template ([#99](https://github.com/xseman/pando/issues/99)) ([92537a4](https://github.com/xseman/pando/commit/92537a4a6b770ca410f03b81b4bd65387f290d68))
* ask for before and after pictures in pull requests ([2839e25](https://github.com/xseman/pando/commit/2839e25a6f134beb949021bcc2835748244f24a0))
* **readme:** cut Install to the command and what is good to have ([345c901](https://github.com/xseman/pando/commit/345c901477dc5121f43eac0be545efc0c3b8bee8))
* **readme:** warn that pando is a pre-release ([535b91c](https://github.com/xseman/pando/commit/535b91cef2084f2f0c4c3ad787069290033b00bf))


### Testing

* **daemon:** have the killed child name itself on Windows ([15265ab](https://github.com/xseman/pando/commit/15265ab19a0c3ddd73fbf0e4562264b245b74de9))
* **daemon:** open the shell as wide as the test reads it ([592bda0](https://github.com/xseman/pando/commit/592bda09996933d37e7295bf507960b55f972554))
* **ui:** click the keys named under a box ([3967200](https://github.com/xseman/pando/commit/3967200c3b40d1da3f6bc6f3d60859d464e45535))

## [0.24.1](https://github.com/xseman/pando/compare/v0.24.0...v0.24.1) (2027-01-01)


### Bug Fixes

* **git:** let go of old diffs while Current changes is open ([317ba9c](https://github.com/xseman/pando/commit/317ba9c37c32aa29bc3825a630f72753c07bf5c2))
* **lsp:** close a language server that stopped reading ([7b7ee24](https://github.com/xseman/pando/commit/7b7ee24aa8f08e14fad73ae9cf41f59c552b83ed))


### Performance Improvements

* **git:** discard many files with a few git commands ([#93](https://github.com/xseman/pando/issues/93)) ([ef0d333](https://github.com/xseman/pando/commit/ef0d333cbec3f06ff3b54a06b1daeb0b8db201c1))


### Build System

* **deps:** bump the actions group with 3 updates ([a3b9396](https://github.com/xseman/pando/commit/a3b9396ed07adbf6f23eaf1d64d0fdbc40bfcdcc))


### Testing

* **git:** hold kept patches and entries to their own size ([d0ad922](https://github.com/xseman/pando/commit/d0ad92280e6cfc60d832a1621dbf36c02251de6e))
* **lsp:** close a stuck server, read past a long stderr line ([da9d111](https://github.com/xseman/pando/commit/da9d111051d31bbef5021511dcee9b3031171156))

## [0.24.0](https://github.com/xseman/pando/compare/v0.23.0...v0.24.0) (2027-01-01)


### Features

* **host:** name the command a moved session brings along ([aa7b406](https://github.com/xseman/pando/commit/aa7b4067fea6d263c698a4adadc4c77c896c874e)), closes [#54](https://github.com/xseman/pando/issues/54)
* **ui:** open a clicked image in a box over the whole screen ([8034cab](https://github.com/xseman/pando/commit/8034cabbb8bfe09f93676a62f96629bc73281f9b))
* **ui:** zoom an image in its box ([dbddb28](https://github.com/xseman/pando/commit/dbddb281b9add9a52bed8ddb45bca3932b5302a6))


### Bug Fixes

* **daemon:** answer while a long conversation is read ([4ff832f](https://github.com/xseman/pando/commit/4ff832fb457e210601675cefd1fb080abe144d53)), closes [#62](https://github.com/xseman/pando/issues/62)
* **daemon:** bring back an agent named by its path on Windows ([6095e45](https://github.com/xseman/pando/commit/6095e4579162820393ee5c9abeb6d156d5bb55b5)), closes [#44](https://github.com/xseman/pando/issues/44)
* **daemon:** cap the size a script can give a session ([b550b41](https://github.com/xseman/pando/commit/b550b4134b9beafff52e5b0175f0228f84625b81)), closes [#52](https://github.com/xseman/pando/issues/52)
* **daemon:** keep a config.toml that is a link into dotfiles ([196529b](https://github.com/xseman/pando/commit/196529b7161e9f2e78236798f89de731349666f2))
* **daemon:** keep a preset's arguments whole over a restart ([6d46234](https://github.com/xseman/pando/commit/6d462346f412bfd5624365480133d6e5185e740f)), closes [#44](https://github.com/xseman/pando/issues/44)
* **daemon:** keep drafts and state.json from other users ([a1a21ee](https://github.com/xseman/pando/commit/a1a21eeb2f5216882063c02fb358756e87b7e105)), closes [#46](https://github.com/xseman/pando/issues/46)
* **daemon:** tell a client of a deleted image once ([a01a848](https://github.com/xseman/pando/commit/a01a848ef9e3a720bda58dc32a178e51ab67f80f)), closes [#56](https://github.com/xseman/pando/issues/56)
* **daemon:** trust no runtime directory another user made ([3184366](https://github.com/xseman/pando/commit/31843664f2e030f2b826509dd7c683b0611ba0ad)), closes [#45](https://github.com/xseman/pando/issues/45)
* **daemon:** write one draft at a time ([862c96b](https://github.com/xseman/pando/commit/862c96b5bcf7430f72219c8e8064415e7f40adad)), closes [#59](https://github.com/xseman/pando/issues/59)
* **deps:** build with go 1.26.12 and x/text 0.41.0 ([cc642b7](https://github.com/xseman/pando/commit/cc642b7ab6356a8a25ef23809eb530c7f2aa0ce6)), closes [#43](https://github.com/xseman/pando/issues/43)
* **git:** discard any number of new files ([677eb3f](https://github.com/xseman/pando/commit/677eb3fb8c123779201e264799de2fb2870c5588)), closes [#60](https://github.com/xseman/pando/issues/60)
* **git:** keep a new file's text when its change is discarded ([8fecfee](https://github.com/xseman/pando/commit/8fecfee6cfb078d69cdd9dc18bf608878b1b9d12)), closes [#60](https://github.com/xseman/pando/issues/60)
* **host:** keep a move from a host to its own place ([f1c4aa9](https://github.com/xseman/pando/commit/f1c4aa9a874ca336862ce19069fa5916c7df8d54)), closes [#53](https://github.com/xseman/pando/issues/53)
* **host:** refuse an option as a branch and name the new folder ([f8e714b](https://github.com/xseman/pando/commit/f8e714b46402e3b35cded44661f987adcd9a1bb9)), closes [#53](https://github.com/xseman/pando/issues/53)
* **lsp:** keep a rename off lines that moved ([22b5a81](https://github.com/xseman/pando/commit/22b5a818962832df40493153a2556aed6b6237d2)), closes [#51](https://github.com/xseman/pando/issues/51)
* **lsp:** keep a server's edits in the workspace ([4913cd4](https://github.com/xseman/pando/commit/4913cd4ed4456607234b9d13b1ca7f97b91d62ae)), closes [#51](https://github.com/xseman/pando/issues/51)
* **lsp:** look for a file in the way before the first edit ([56ae5e6](https://github.com/xseman/pando/commit/56ae5e604031c02fe9382875427711258e816f92)), closes [#51](https://github.com/xseman/pando/issues/51)
* **lsp:** rename everywhere or nowhere ([cede44c](https://github.com/xseman/pando/commit/cede44c331940b1040a226096ce3727ec6287067)), closes [#51](https://github.com/xseman/pando/issues/51)
* **lsp:** survive a broken Content-Length ([23d7ed7](https://github.com/xseman/pando/commit/23d7ed701ca4cb6b26c4254d48e89be7becdaaa0)), closes [#51](https://github.com/xseman/pando/issues/51)
* read option-like tags as tags, leave huge images undecoded ([8a19623](https://github.com/xseman/pando/commit/8a19623f35dbd31f94dc71674c2faaa7433fc31b)), closes [#61](https://github.com/xseman/pando/issues/61)
* **ui:** end a search that meets a very long line ([f586fda](https://github.com/xseman/pando/commit/f586fda39bdbb8b1f88676f304b32e0dfabe956d)), closes [#55](https://github.com/xseman/pando/issues/55)
* **ui:** keep a flag in sight while its session works ([5779a84](https://github.com/xseman/pando/commit/5779a84d3054f8451aad25530568661d75a381a6))
* **ui:** keep control characters in names and files from the terminal ([f96c295](https://github.com/xseman/pando/commit/f96c295181584839b830ad6fb36c37dbb8e1e3bf)), closes [#48](https://github.com/xseman/pando/issues/48)
* **ui:** keep escapes out of tips, problems and a dragged tab ([adca39e](https://github.com/xseman/pando/commit/adca39e495e6bf4934bb472a99f5cc8e7b2b3ef8)), closes [#48](https://github.com/xseman/pando/issues/48)
* **ui:** keep the cursor inside a draft shorter than its file ([55a170d](https://github.com/xseman/pando/commit/55a170d867a14f3e7a79e2d5013d03d1731df097))
* **ui:** keep the untitled text of two TUIs apart ([0d4b146](https://github.com/xseman/pando/commit/0d4b1462a1bfdcf849346ea5199af3c2fce0a64f)), closes [#59](https://github.com/xseman/pando/issues/59)
* **ui:** keep unsaved text the daemon did not take ([7c0f2ae](https://github.com/xseman/pando/commit/7c0f2ae54c962b98f867a9d010b30afedf6c801e)), closes [#59](https://github.com/xseman/pando/issues/59)
* **ui:** leave a file cut at 1 MiB without change marks ([2685d41](https://github.com/xseman/pando/commit/2685d41afa5bf739c6854dff4a1ff112e6adf618)), closes [#57](https://github.com/xseman/pando/issues/57)
* **ui:** run nothing from node_modules that came with a clone ([f366218](https://github.com/xseman/pando/commit/f3662188a39c3a2d91f9c3f9c719b7320efb78eb)), closes [#50](https://github.com/xseman/pando/issues/50)
* **ui:** show a file's escapes and open no local file for a host ([8b95c4a](https://github.com/xseman/pando/commit/8b95c4a759686e0e8bb36d2a564e0222e095cb99)), closes [#48](https://github.com/xseman/pando/issues/48)
* **ui:** show a reference in a large file without a freeze ([be62879](https://github.com/xseman/pando/commit/be62879ebcaa458b2ac5da91c8a7cdfbdc70bd02)), closes [#55](https://github.com/xseman/pando/issues/55)


### Performance Improvements

* **ui:** keep the text of all changes once ([0cda3c3](https://github.com/xseman/pando/commit/0cda3c306a2bc3303ea7fd07b1ff8ce4dc1aede7)), closes [#55](https://github.com/xseman/pando/issues/55)
* **ui:** pause before find searches running output again ([c0ee594](https://github.com/xseman/pando/commit/c0ee594cbbf10e2be85e05e5ae1f3d3df7f81720)), closes [#62](https://github.com/xseman/pando/issues/62)


### Documentation

* say that the socket acts as the user ([6cb17dc](https://github.com/xseman/pando/commit/6cb17dcfdcce0d08ae713a4e5da6ad00882e40c9)), closes [#49](https://github.com/xseman/pando/issues/49)
* **skill:** say that the socket acts as the user ([a1751f5](https://github.com/xseman/pando/commit/a1751f59670468d909e397d0128f213a5184623f)), closes [#49](https://github.com/xseman/pando/issues/49)


### Maintenance

* check for known vulnerabilities ([69d321a](https://github.com/xseman/pando/commit/69d321ab1ac0a1494a2950716494fc3a21730f96)), closes [#43](https://github.com/xseman/pando/issues/43)
* pin the actions to commits ([dd78751](https://github.com/xseman/pando/commit/dd78751bff9bd11cc9f798c98346b25eca98509a)), closes [#47](https://github.com/xseman/pando/issues/47)


### Testing

* **daemon:** close a host's link with the connection it is taking ([16c3c89](https://github.com/xseman/pando/commit/16c3c8956afa470e40b9bb6a0de0e2b10ef63a5c))
* **daemon:** let go of a test's hosts before the next one starts ([a2249f1](https://github.com/xseman/pando/commit/a2249f13109229306f2b4564fce135a25bca7850))
* **daemon:** let the heap shrink under the scrollback test ([2a9e27d](https://github.com/xseman/pando/commit/2a9e27d4dae6487f6cde1bab6884b6cf34de64c2))
* **daemon:** wait for a started process to run its program ([7b3cdb2](https://github.com/xseman/pando/commit/7b3cdb2c350fc35fb773076779360fdab603ac45))
* **proto:** count a call before its answer ([76a54a9](https://github.com/xseman/pando/commit/76a54a99afe2b0025e5b488cc47450e73927115b))

## [0.23.0](https://github.com/xseman/pando/compare/v0.22.0...v0.23.0) (2026-12-31)


### Features

* **host:** measure a machine's GPU ([2d0bbb3](https://github.com/xseman/pando/commit/2d0bbb3741341d36d12da999d2a8cd7916a378b5))
* **ui:** bring a hidden panel back by a button beside the tabs ([c9cd30b](https://github.com/xseman/pando/commit/c9cd30b2747d8882563d32cbb45cfc431f20d45d))
* **ui:** flag a session with a button on its row ([1515255](https://github.com/xseman/pando/commit/15152558a60922bb77c77db5e3caf505aa5be14f))
* **ui:** group a session's tip and open it over its row ([6dae0cd](https://github.com/xseman/pando/commit/6dae0cd97d0e588970651bbf19798f93bc9bd451))
* **ui:** pick what a host's card says of its load ([66e0336](https://github.com/xseman/pando/commit/66e033650be72c2b8ae018371d87296d33a3b380))
* **ui:** pull a side panel shut by its edge ([d637cc9](https://github.com/xseman/pando/commit/d637cc9236544ac35560c51e468fd6055dfee84e))
* **ui:** show each machine's GPU beside its CPU ([1a52802](https://github.com/xseman/pando/commit/1a52802fd7c9b5eb0e5f414c3d163e4694b27122))
* **ui:** show the profile's limits in a session's tip ([4cccfcf](https://github.com/xseman/pando/commit/4cccfcfd3643f1269af9c363dc20729ab8e19dc9))
* **ui:** turn a host's card off ([82b93a9](https://github.com/xseman/pando/commit/82b93a9cae8f64280814f8d7680b24ddd882355c))


### Bug Fixes

* **daemon:** list a claude subagent resumed after it finished ([a763e69](https://github.com/xseman/pando/commit/a763e694ebc0dc08596d03e0184a2509192f5a59))
* **font:** cut the icons font from what pando draws ([7784c94](https://github.com/xseman/pando/commit/7784c94a9d3bd5d74c0e77d2a38d6ca66541f000))
* **ui:** discard in Changes shows the discard arrow again ([5434437](https://github.com/xseman/pando/commit/5434437f32da510a58c795f5f69eaefe1bdd8f2b))


### Documentation

* **ui:** name the buttons a session's tabs go without ([5bec0c7](https://github.com/xseman/pando/commit/5bec0c7aa94bf1ff48c03527f2912c6621ac21c9))

## [0.22.0](https://github.com/xseman/pando/compare/v0.21.0...v0.22.0) (2026-12-29)


### Features

* **daemon:** answer request after request on one connection ([eef715b](https://github.com/xseman/pando/commit/eef715bf793024f19a270a92823d82354a7fd62d))
* **daemon:** let session.screen wait until the session draws ([76594c0](https://github.com/xseman/pando/commit/76594c064c1187b8906afcf9837633a56d3ecd78))
* **daemon:** name the runtime directory to every session ([f0861ca](https://github.com/xseman/pando/commit/f0861ca8bb5016813708168a802b6beca1102628))
* **daemon:** share this machine's microphone with a host ([5cc8a75](https://github.com/xseman/pando/commit/5cc8a75a2698b4fd2d578a55b8a407d8536d7856))
* **host:** say which version an update brings ([5918ee7](https://github.com/xseman/pando/commit/5918ee7bb0d1ce8af5764e16444bf4c92d821e5a))
* **session:** name the project before its host in Sessions ([a27a7f5](https://github.com/xseman/pando/commit/a27a7f5fcbda411a1474176d744e8b4428748ab0))
* **session:** open a host's card over its name ([8dcad24](https://github.com/xseman/pando/commit/8dcad248bba4e9c128cd74963fefb5100414c23c))
* **session:** put a host on its project's line in Sessions ([4ca74a9](https://github.com/xseman/pando/commit/4ca74a96a366f3a47cab5682eb351049a39bb27c))
* **session:** show a host's card beside Sessions ([c90dbca](https://github.com/xseman/pando/commit/c90dbcab163a48effb9f8c06a88609a52128795b))
* **ui:** draw what is typed on a host before its screen comes ([fceb098](https://github.com/xseman/pando/commit/fceb098f3f40de2e5f4fcad09902b8b8e827d602))
* **ui:** share the microphone from a host's menu ([3f1cbcb](https://github.com/xseman/pando/commit/3f1cbcbf2bb25d2c9726ac6eeb0b43edb417657a))


### Bug Fixes

* **daemon:** ignore quoted interrupt hints in Codex answers ([f56df17](https://github.com/xseman/pando/commit/f56df178c1f7b02751cf90ac05f88545ebdc8529))
* **usage:** put a pool's name over its limits, not in a column ([090d1b3](https://github.com/xseman/pando/commit/090d1b39b2bad465867f5d6d009eb2f59c02d14d))


### Performance Improvements

* **ui:** show a key typed on a host after one trip there ([64ea0b2](https://github.com/xseman/pando/commit/64ea0b23ab25f248b7a7686faf6422088bfaa034))


### Documentation

* **demo:** put the recordings on a white plate with a smaller margin ([e242212](https://github.com/xseman/pando/commit/e242212b604fcba4d04ce70847cb9b1f371826fa))
* **demo:** zoom the README picture in on the agent ([34e0621](https://github.com/xseman/pando/commit/34e0621309cd2ad2d4027e6dfd22f09a9f440b7e))
* **readme:** put install and quick start before the features ([6190185](https://github.com/xseman/pando/commit/61901856f1c39d385c6f5bf0ba9b95ea526e5720))


### Testing

* **daemon:** look for a wait itself, not at a count of goroutines ([b5ac4ec](https://github.com/xseman/pando/commit/b5ac4eccda5e74692f1ab2d36287457f2ee36eda))

## [0.21.0](https://github.com/xseman/pando/compare/v0.20.0...v0.21.0) (2026-12-27)


### Features

* **editor:** draw a host's images ([de02bbf](https://github.com/xseman/pando/commit/de02bbf66b3796ee6bdde48df4bc9925096a8183))
* **menu:** nest what grows in menus beside their row ([ca00ec9](https://github.com/xseman/pando/commit/ca00ec95861b48982733f05e902acb906352fd98))
* **menu:** open a nested menu to the left when the right has no room ([2eb1685](https://github.com/xseman/pando/commit/2eb16859414f9132cea18f4c1a3eab26bae7d244))
* **session:** deepen the fill of the session on screen in Sessions ([2402c9d](https://github.com/xseman/pando/commit/2402c9d4720b6248007a23f34e55478479865e03))
* **session:** fill the row of the session on screen in its state's color ([1fc8051](https://github.com/xseman/pando/commit/1fc80511109513a6eb267840574edc965d69c5f3))
* **session:** start sessions and pick profiles from menus at the pointer ([05062bf](https://github.com/xseman/pando/commit/05062bfe09b18924bfb6ff622b218876d56b2c67))
* **terminal:** open a link in the default browser from its menu ([b01f8b7](https://github.com/xseman/pando/commit/b01f8b78c08bc0e901f38877d0ee2c4c62557046))
* **terminal:** put buttons over a link the mouse rests on ([4ff9f3b](https://github.com/xseman/pando/commit/4ff9f3bfe05b036d72bb1b85b1a9589b9c3fea62))


### Bug Fixes

* **daemon:** see worktrees changed by hand on a host ([ff42608](https://github.com/xseman/pando/commit/ff426089759e1afc9feacba9069b0d1e9237bc65))
* **editor:** show a host's file size and refuse to open it here ([5bca8ba](https://github.com/xseman/pando/commit/5bca8ba5ef6f7b0fd1fbadccaaf2bb79d06edaa7))


### Testing

* **daemon:** make no host socket once the daemon has closed ([70b6f78](https://github.com/xseman/pando/commit/70b6f78ea8aaba2a4e1ddad83a90a3df6ea59c32))
* **daemon:** wait for the text on the alternate screen ([b6a01bf](https://github.com/xseman/pando/commit/b6a01bfb1e4776bd528c2740a3e0feea08d9a90a))
* **git:** point the odd symlink at a target of another size ([45152b3](https://github.com/xseman/pando/commit/45152b3376b3d04d2e39b1261a19bf8125dab987))

## [0.20.0](https://github.com/xseman/pando/compare/v0.19.0...v0.20.0) (2026-12-26)


### ⚠ BREAKING CHANGES

* panel_border now colors the lines between panels, and box_border the frame of menus and tips.
* the buttons in the headers and under the pointer, the path above a file, the shell menu and the position, indentation and problem counts in the bottom row are gone; their commands stay on keys, in the palette and in the right-click menus.
* left, right, width, width_right, panel_borders, group_hover, breadcrumbs, terminal_position, terminal_height and terminal_open are gone from config.toml. The panel's width and the terminal's height carry over to state.json, and the first save keeps the old file as config.toml.bak.
* the eleven keys in config.toml are read past and leave the file at its next save.
* **ui:** keep Machines as a page only
* **ui:** spaces_sort, spaces_group, spaces_project_sort, spaces_hide and profile_initial are gone from config.toml and settings.set; an old config with them still loads.
* **ui:** make Usage a page in the main area
* **ui:** the commands git.commitSync and git.publishBranch are gone; use git.commitPush and git.sync.
* **ui:** branches, stashes, remotes, worktrees and tags are no longer listed in Source Control; the commit list is on H, a file's history on Show File History.
* bring the icons in the binary, drop the Nerd Font download and emoji
* **ui:** drop the text effects and the animations setting
* **ui:** drop moving sessions and worktrees by hand in Sessions
* **ui:** keep Usage in one order, the soonest reset on top
* **ui:** drop the AI commit message

### Features

* bring the icons in the binary, drop the Nerd Font download and emoji ([35e4101](https://github.com/xseman/pando/commit/35e4101e5dc7a9aa06a2d230945adb43858cf88f))
* **cli:** pick the hosts to add or update in a terminal ([726b7f4](https://github.com/xseman/pando/commit/726b7f4ade9bd6cec7eeb8f769224b007f96df9f))
* **daemon:** drop Usage from the columns of an old config ([8654650](https://github.com/xseman/pando/commit/8654650263adfcafcc7179231830608f5d290d55))
* **daemon:** give a session one snake_case name, synced with claude ([0d2416b](https://github.com/xseman/pando/commit/0d2416bf449c6ac6d3822382ab560296d9041fb5))
* **daemon:** install a release on a machine of another system ([598cf4d](https://github.com/xseman/pando/commit/598cf4d8992e1c156537d71cd3e274a1b81d5f68))
* **daemon:** make session names unique per project, never claude's own ([740aa57](https://github.com/xseman/pando/commit/740aa57b1c4ff3f2de94d9ef795e9fd477ebc140))
* **daemon:** measure how busy a machine is ([70c685e](https://github.com/xseman/pando/commit/70c685ef4676d0abbc738b076c911bafef24d955))
* **daemon:** tell each machine host find lists its system and pando ([0ecc5de](https://github.com/xseman/pando/commit/0ecc5de9c9f83c52961548df87770efe2d265171))
* **editor:** play GIFs, animated PNGs and videos ([4a1dc17](https://github.com/xseman/pando/commit/4a1dc17921717a278bf5a207aaa39e210f36c10b))
* frame every panel and light the one with the keyboard ([32b5326](https://github.com/xseman/pando/commit/32b5326a7308bbf24c706e679338a1425264e9e6))
* move a host's session between its machine's profiles ([ab64a3f](https://github.com/xseman/pando/commit/ab64a3f40215c46b46e84c9d0e0765738693e6d4))
* put tabs on a bar and drop the frames around panels ([d93d457](https://github.com/xseman/pando/commit/d93d457b8e3d4ef93284e020ff20f7c9de39e4cb))
* **session:** draw an agent's images in its session ([d9d01d1](https://github.com/xseman/pando/commit/d9d01d13a2ed40d5ba8f20dd80b7c6e5e74ffe3d))
* **session:** offer to continue the turns a restart cut off ([cff9ced](https://github.com/xseman/pando/commit/cff9ced0959cae5e474261a49c5e46d5749f9cae))
* switch Files, Changes, Usage and Machines off in Settings ([890023f](https://github.com/xseman/pando/commit/890023f2c1e3bcc186d815701aa0fd9367274466))
* **ui:** act on a row of Changes with the mouse ([c9fab09](https://github.com/xseman/pando/commit/c9fab092bceb4e552fe07aea8c50dd7c28933da5))
* **ui:** box the terminal's tabs and add a + for a new shell ([e4c6d0a](https://github.com/xseman/pando/commit/e4c6d0a5279485c821a874b8d84580e55bd81afd))
* **ui:** bring back the commit button in Changes ([bfb05c1](https://github.com/xseman/pando/commit/bfb05c17071af52975c65bb440dff9fe5d64cefa))
* **ui:** bring back the new session and resume buttons in Sessions ([9edc16d](https://github.com/xseman/pando/commit/9edc16d9d81a97037e75d7018be9596955b4c0e5))
* **ui:** calm the sessions list, bring back the profile and pin buttons ([0e167b1](https://github.com/xseman/pando/commit/0e167b1cdcde79f4409483b36bdf286bdb34f94d))
* **ui:** count a file's conflicts beside its tabs ([be48dcf](https://github.com/xseman/pando/commit/be48dcf2f3bf9d319450b72f00a1f69ba31b33bd))
* **ui:** drag a Usage profile as a Sessions project ([4c65ec9](https://github.com/xseman/pando/commit/4c65ec99f5b0c50fa7c8c6dcbd47926fb0453a9c))
* **ui:** drag the panel's tabs to a second panel on the right ([844ba02](https://github.com/xseman/pando/commit/844ba028c4efdaec8b7cc1483c91cb0822c77769))
* **ui:** draw every panel in the same thin frame on the page's own background ([1fb5aec](https://github.com/xseman/pando/commit/1fb5aec947b532eb30b0257982368682aba49a02))
* **ui:** drop creating a GitHub repository and adding a remote ([3813d57](https://github.com/xseman/pando/commit/3813d57366614ac374303c226ca6fd087fae189b))
* **ui:** drop Source Control's drawers, Tools strip and Compare ([b90f0f7](https://github.com/xseman/pando/commit/b90f0f73ab13675a582851e067390cd785139f3c))
* **ui:** drop the AI commit message ([5c26356](https://github.com/xseman/pando/commit/5c2635688b8dfbffb1fe95d7b437128317fa43fa))
* **ui:** fill a session's tab with the color of its state ([4a2a70c](https://github.com/xseman/pando/commit/4a2a70cba017ff22eb46b90e24e50856e26b6468))
* **ui:** fold the files of a diff that spans several ([3b75446](https://github.com/xseman/pando/commit/3b75446b3e791107d0699d040b459607ca9a7a05))
* **ui:** give Search its switches, summary and rules back ([8d5b4b8](https://github.com/xseman/pando/commit/8d5b4b8c8d02240c69d2cdef511bceca78954445))
* **ui:** give Search, Usage and Machines their tabs in the panel ([70eb1e5](https://github.com/xseman/pando/commit/70eb1e55a2105d55fbb84897204b36226b05d645))
* **ui:** go into the diff with o in Source Control ([5e76db6](https://github.com/xseman/pando/commit/5e76db66dd80705e179c4af2ea82bd1881c3f1af))
* **ui:** go to the files and the changes from a session and back ([322497f](https://github.com/xseman/pando/commit/322497fbeb5f74f6e035d62d25a5d897bf7e7507))
* **ui:** group Usage by provider and let its profiles move ([50115f8](https://github.com/xseman/pando/commit/50115f8bf603c91f5d66e16225ce567df64badce))
* **ui:** hang the Sessions rows on tree lines again ([f2f2b64](https://github.com/xseman/pando/commit/f2f2b640a3d60d83778c754a2914b51f53486acf))
* **ui:** keep Machines as a page only ([22d60be](https://github.com/xseman/pando/commit/22d60bea411e39cd5a74f1f6a402da8470242641))
* **ui:** keep session tabs in place on a click ([5fbda8c](https://github.com/xseman/pando/commit/5fbda8cf734bf8c0a2babf3cdf0578a085a39624))
* **ui:** keep Sessions in a fixed order, with more air around its rows ([d91934e](https://github.com/xseman/pando/commit/d91934eb16374904c36a87b1ca1b34489430d250))
* **ui:** keep the menus behind ≡ by default, Quit last in them ([2a875a2](https://github.com/xseman/pando/commit/2a875a246f5294cb054dd15024500590d1c52a37))
* **ui:** keep the side panels hidden over a restart ([9a67251](https://github.com/xseman/pando/commit/9a67251ce571392d25da63c69810fa6ffcf4de18))
* **ui:** keep Usage in one order, the soonest reset on top ([237074a](https://github.com/xseman/pando/commit/237074a97e9d49454a237285818b825e88fd8335))
* **ui:** list a project on several machines once in Sessions ([454f419](https://github.com/xseman/pando/commit/454f41995168c35620ee7e96c5f2940ad9a3ca99))
* **ui:** list the commits with H, a branch's whole diff first ([adca29e](https://github.com/xseman/pando/commit/adca29e7ee3a873d4933324fd095beb6c38673ca))
* **ui:** make the Machines page a table of machines ([ea39071](https://github.com/xseman/pando/commit/ea39071fb23b281e29601f3ac6de1ee898c231ac))
* **ui:** make Usage a page in the main area ([b32139b](https://github.com/xseman/pando/commit/b32139b2b4c43a6955de79790e90236dee7b4998))
* **ui:** mark machines with an older pando and update them all ([97d6199](https://github.com/xseman/pando/commit/97d6199099cbf93500b70f40cf79feb3fdc87994))
* **ui:** maximize an agent's image with a click ([77a7b7a](https://github.com/xseman/pando/commit/77a7b7ac272a5f3a62ad2aefb2d8facb84de3669))
* **ui:** maximize an image file on a click ([4105dd1](https://github.com/xseman/pando/commit/4105dd17cef3feafffbb076f913c4560ee78a941))
* **ui:** move a project's awake sessions to another profile ([b08b899](https://github.com/xseman/pando/commit/b08b899b3d35f03f87b4a7728166b90ef92e065e))
* **ui:** one joined line around the panels, the tab in front in a box ([49fe021](https://github.com/xseman/pando/commit/49fe0211b18f775ffcf91e5bc6e814eb06cfbc61))
* **ui:** one order in Sessions, what waits for the user first ([86ee629](https://github.com/xseman/pando/commit/86ee629a53743f3871ea52eda50057cea1881c7e))
* **ui:** open a file's menu from its tab or from ⋮ after the tabs ([6c4f056](https://github.com/xseman/pando/commit/6c4f05622d8b513e1366ad2384ad2f5d3c6d814c))
* **ui:** open Settings in a tab instead of a box ([fc33e66](https://github.com/xseman/pando/commit/fc33e66d8f03b73b7c73f7acf7cb3d318e2545f8))
* **ui:** open Usage and Machines in the side panel, drag any view out as a tab ([fea6a4a](https://github.com/xseman/pando/commit/fea6a4aea46a4860a52ece73825f768857df24ed))
* **ui:** outline the tab under the mouse as the one in front ([0618d6b](https://github.com/xseman/pando/commit/0618d6bc7b6cf16dfabef1024237b9de5053b918))
* **ui:** put the host's name before its project in Sessions ([69dcbff](https://github.com/xseman/pando/commit/69dcbff8baaf2c88aa74197c4ae251de7f8fe651))
* **ui:** put the menus on a row on top, or behind ≡, by a setting ([29b24f3](https://github.com/xseman/pando/commit/29b24f3f903fd57c2e197dc3e921ef6af7ff06af))
* **ui:** put the path actions and Reopen Closed File in the File menu ([232a597](https://github.com/xseman/pando/commit/232a5976a5488dc9b375804316b0729858fd8591))
* **ui:** reopen the last closed file with ctrl+shift+t ([c1a6b51](https://github.com/xseman/pando/commit/c1a6b5166dcb859d7ea926329a251b9bcd83f14f))
* **ui:** scroll the tabs that do not fit ([173d82e](https://github.com/xseman/pando/commit/173d82ed29f1c8f6ca13a1dc23882e551e04c3ca))
* **ui:** scroll the tabs while one is dragged onto an arrow ([8f5a74b](https://github.com/xseman/pando/commit/8f5a74b6126f3e546d5889898d0e5c4b3efcc153))
* **ui:** shape the mouse pointer by what is under it ([a227191](https://github.com/xseman/pando/commit/a227191122685661d0baa646a54382f0da7baecc))
* **ui:** show a failed git command's whole output in a window ([4214d3e](https://github.com/xseman/pando/commit/4214d3e58eff11d30a7df6d1ce806040022c73fe))
* **ui:** show a file's history from the file itself ([ca2c561](https://github.com/xseman/pando/commit/ca2c5610281864d644b6ffd474aecc3c6ea4c09a))
* **ui:** show every uncommitted change in one tab ([6e15179](https://github.com/xseman/pando/commit/6e1517915b94adb6b08f3bfce0db2349caeb2ed4))
* **ui:** show the cursor's line and column in the bottom row ([768d2dd](https://github.com/xseman/pando/commit/768d2ddfa4c9509a18d478b824ae306d687a795f))
* **ui:** stage, unstage and revert lines in Current changes ([25d63be](https://github.com/xseman/pando/commit/25d63be4eb0a53ffdf93bc31bed26d8b4deda986))
* **ui:** start a project's tree in Sessions from a dot ([706e4ce](https://github.com/xseman/pando/commit/706e4ce84692112632f8515453c1de069e4ac2de))
* **ui:** stick the folder scrolled into in Files and Changes ([7594625](https://github.com/xseman/pando/commit/75946258c41acd60d82e42c7f429e7105a579653))
* **ui:** switch a Markdown file's rendering from a button after the tabs ([32e2131](https://github.com/xseman/pando/commit/32e2131e0d0f37363cbfc3a522100c9fecfd8a14))
* **ui:** turn a working session's glyph again ([3c8463b](https://github.com/xseman/pando/commit/3c8463b89abe4ff6c05796a71cb040b1a921ff67))
* **ui:** write notes on a diff and send them to the agent ([4268bcb](https://github.com/xseman/pando/commit/4268bcb4b5ef537d4a510b9a52e4204976f6d8be))


### Bug Fixes

* **cli:** name every method and session command in the help ([934f946](https://github.com/xseman/pando/commit/934f946f5d253a6de402a0e8a8c5f133280260ad))
* **cli:** open main.go:7 as a file here, not on a machine ([2f128b2](https://github.com/xseman/pando/commit/2f128b2abbac6ce9b600a8942b8a4df9db7c40c8))
* **cli:** pando stop waits for the daemon to be gone ([1ac7889](https://github.com/xseman/pando/commit/1ac78893b73431cfa221c4a28e6d2d1226d56b35))
* **daemon:** change nothing when a settings patch is refused ([65fa781](https://github.com/xseman/pando/commit/65fa781d9ad7a57d947d39d3713d8db986585c04))
* **daemon:** do not call a host's finished update a failure ([91502d5](https://github.com/xseman/pando/commit/91502d5a890fa59dcfb08746bcffaf22472e1049))
* **daemon:** keep a moved profile where it was put over a refresh ([517a592](https://github.com/xseman/pando/commit/517a5920162491149dcd4d75be63a8b4db008699))
* **daemon:** keys for a session nothing reads stopped every session ([1812b29](https://github.com/xseman/pando/commit/1812b29a668777807ef49cee5bd22c0f7645addd))
* **daemon:** read icons = "emoji" as icons only where the font is there ([a5deac2](https://github.com/xseman/pando/commit/a5deac2f37179d189e6e2a8c9b5a7e22448f0f48))
* **daemon:** refuse a second daemon on the same state.json ([68f4075](https://github.com/xseman/pando/commit/68f4075b247f28b960cf680176c12b3f1ef1a157))
* **daemon:** refuse input a session has no room for ([2e9acc5](https://github.com/xseman/pando/commit/2e9acc55741dbfa1ddadf55512e625f2631b8222))
* **daemon:** repeat a character outside ASCII when a program asks to ([b7ee971](https://github.com/xseman/pando/commit/b7ee971ede87edde2dadd79f56f729059d01eff4))
* **daemon:** resume the conversation an empty job copy was made of ([2cca52d](https://github.com/xseman/pando/commit/2cca52d631cbbc8c8ea43740a39c0779a0ba06e8))
* **editor:** lose no text over a tab switch, a slow load or Save As ([d548429](https://github.com/xseman/pando/commit/d54842908e98f8687bd85e7b45190d36e0ddfee6))
* **editor:** read no staged text for a binary file ([f642c51](https://github.com/xseman/pando/commit/f642c512b18289ebc66849822568ffd192b2dd7e))
* find the same daemon over an ssh without XDG_RUNTIME_DIR ([a1dac06](https://github.com/xseman/pando/commit/a1dac067f5391b6e911d755f9e0ae7dd90d3af91))
* **git:** diff a renamed file against the path it had ([3b84c45](https://github.com/xseman/pando/commit/3b84c45b76e92ad9e7253618ac551ec3abc1e66c))
* **git:** keep a folder that took the place of a tracked file ([d8a4bbf](https://github.com/xseman/pando/commit/d8a4bbfae705477576d9f124f2fd73761591231f))
* **git:** keep a repository that took the place of an untracked file ([ed2008d](https://github.com/xseman/pando/commit/ed2008d3f143ee6e0b87578fe11b02a8e5ba15f7))
* **git:** keep the user's diff config out of a file's patch ([f849f0f](https://github.com/xseman/pando/commit/f849f0feeadb31b8f579f9c37d4796555c3441aa))
* **git:** leave untracked files out first when listing too many ([cd3bda3](https://github.com/xseman/pando/commit/cd3bda3b36f8e2092b04a018124ac8316eb83075))
* **git:** publish the branch the remote picker names ([50b4521](https://github.com/xseman/pando/commit/50b452171c66a317ef95a6544a35dbe0e122f14e))
* **git:** read a file renamed in the working tree alone ([581e514](https://github.com/xseman/pando/commit/581e5145f14144b985f49950643cc36205d7b5e9))
* **git:** read a plain diff whatever the config draws ([f05b82c](https://github.com/xseman/pando/commit/f05b82ccbe1b496aa14489d3f75e0752131bc5dd))
* **git:** refuse the lines of a diff that is not of the staged text ([d4c9553](https://github.com/xseman/pando/commit/d4c9553f841b25dd91671c2774a77b09ac4c453e))
* **git:** refuse to revert selected lines of a symlink ([c30e71e](https://github.com/xseman/pando/commit/c30e71e324b3526d0d44d59aefd2adba29e3e9bb))
* **git:** show a commit or a branch without the configured external diff ([adcbaaf](https://github.com/xseman/pando/commit/adcbaafbec0ff1767ad61f25da6a5395f92a68ea))
* **git:** stage a quick diff's change in the file's own folder ([c953604](https://github.com/xseman/pando/commit/c9536049a607cc2c8e50f290673b696baaf8428d))
* **git:** stage a quick diff's change with its own line endings ([780490a](https://github.com/xseman/pando/commit/780490a5c153c41133f6b0e679c79d07736b75a1))
* **git:** stage the lines of a submodule or a deleted file whole ([21f5638](https://github.com/xseman/pando/commit/21f563856ff2a1746b4cf0165268cf7cb92a7483))
* **git:** take a name with brackets as that file, keep nested repositories ([33b0d11](https://github.com/xseman/pando/commit/33b0d113c07eaf0c9d0d4a814b86b9a0f2e36228))
* **git:** unstage an edited file before the first commit ([950f72c](https://github.com/xseman/pando/commit/950f72cff2413d283bdd84f404c6054ff48d5492))
* **lsp:** leave a file written since alone when a code action deletes or replaces it ([0ccdcfb](https://github.com/xseman/pando/commit/0ccdcfb32e55e1af197c6d93409abea139e0b2b1))
* **lsp:** refuse a rename or a quick fix over a file changed since ([93ff2ba](https://github.com/xseman/pando/commit/93ff2ba0ce4d0813f7c96649092df688c7ed0ba0))
* **proto:** read broken UTF-8 of a screen line by line ([c0a51f6](https://github.com/xseman/pando/commit/c0a51f622bb7a2177a5038bcde38e28c9a3729fb))
* **session:** kill only the session confirmed ([f8f9a76](https://github.com/xseman/pando/commit/f8f9a767b4d7776851e09598768d3e25a4ab5643))
* **ui:** act on the project, the machine and the session shown ([2e1db9f](https://github.com/xseman/pando/commit/2e1db9f38b4def1a8bb21d6875f403856930f031))
* **ui:** act on what an answer or a menu was meant for ([198356c](https://github.com/xseman/pando/commit/198356c5fade4f8d84aba45fbe643cfad289eb8e))
* **ui:** close the hover alone on esc ([dcf9b3a](https://github.com/xseman/pando/commit/dcf9b3a3e2dc62348af0fed21d78e4a8c82d4d83))
* **ui:** color code by the theme, not by the terminal under it ([0180717](https://github.com/xseman/pando/commit/01807174c545f69f1676132819892fa62d38c413))
* **ui:** count 1️⃣ as the two cells it takes where a box cuts a row ([bbff100](https://github.com/xseman/pando/commit/bbff100429801447fdcdf00af2a03e0639d7a063))
* **ui:** crashes in narrow windows, under an open box and on rows that went ([d5e7aa0](https://github.com/xseman/pando/commit/d5e7aa0685bc2dbb2adb50460508aaf4caa63b01))
* **ui:** do not move the tab of a session that has ended ([4e51892](https://github.com/xseman/pando/commit/4e51892a538c69cfd7c3dbc335a7c2f348806f62))
* **ui:** draw a box that starts over the window's top edge ([c868979](https://github.com/xseman/pando/commit/c86897981ef45ff2bbed995ff1f4be184b89d940))
* **ui:** draw a modal in a window narrower than its sides ([cd8bb6c](https://github.com/xseman/pando/commit/cd8bb6c0de0c13ab8024ef8ee990f56ac8f26e67))
* **ui:** draw a project picked up with the first move ([a52c676](https://github.com/xseman/pando/commit/a52c676daa7f70f48a4a4c64055d36906898b329))
* **ui:** draw a terminal of any size ([2e3393b](https://github.com/xseman/pando/commit/2e3393b54f8e6fe9acbacf630daf86f2b8e2287e))
* **ui:** draw images under tmux when the terminal answers late ([0dad90a](https://github.com/xseman/pando/commit/0dad90a97fccc8c567251af0eef8223db665bc46))
* **ui:** edit a file of exactly 5000 lines ([4701726](https://github.com/xseman/pando/commit/4701726d3387b2333596e0727a6efd69d8dbf1e1))
* **ui:** end a drag on escape and when a box opens ([e3d08ec](https://github.com/xseman/pando/commit/e3d08ece9f6ababc0fa441ba99ae5f0638a6febf))
* **ui:** end the lines of a paste with a line feed ([f7dab90](https://github.com/xseman/pando/commit/f7dab9025ad42b31848bc7057b6319ffbee527fa))
* **ui:** expand a selection past a word with a loose accent ([2f26498](https://github.com/xseman/pando/commit/2f264982bb90cef1af6ec9e42fcae13227e436bb))
* **ui:** find a section's settings by its name in Settings ([7236841](https://github.com/xseman/pando/commit/7236841dd6e686664d32dd032f03a02e2c6f03ff))
* **ui:** find where a character starts from the blank before it ([8915bee](https://github.com/xseman/pando/commit/8915beec2efb56e650200bb4444f45fce1e7863d))
* **ui:** fit the side panel's rows for every terminal ([2884c63](https://github.com/xseman/pando/commit/2884c63943874334fa69368407e720a08d52a577))
* **ui:** format a file whose folder is gone ([5fe7c4f](https://github.com/xseman/pando/commit/5fe7c4f7a19f5c9a1aae2970b8a396dd94418c83))
* **ui:** give the keyboard to a file opened or made from a panel ([bfb5b70](https://github.com/xseman/pando/commit/bfb5b706c39ae5efc8ec7533c8224302fc641f33))
* **ui:** go on to the next file after staging one ([e52709c](https://github.com/xseman/pando/commit/e52709c8a57a2855100b4fa9f0b522bfe696a41b))
* **ui:** go to a definition by the unsaved text ([b0115fb](https://github.com/xseman/pando/commit/b0115fbc771776c4fe8bfb57f49065b78d7130ef))
* **ui:** indent the selected lines on tab, outdent on shift+tab ([3c9f28e](https://github.com/xseman/pando/commit/3c9f28e8fff62341da428e422865a5e88807b293))
* **ui:** keep a cell between a cut file name and its git letter ([fbe030a](https://github.com/xseman/pando/commit/fbe030acaa2c0e3aeb779f3b4cdce58fe8aa7fad))
* **ui:** keep a cell between a cut session name and its state ([948a605](https://github.com/xseman/pando/commit/948a605e13715d5dd98f822ca526b393b1d27c4f))
* **ui:** keep a limit's window readable in a narrow Usage ([c560e4d](https://github.com/xseman/pando/commit/c560e4ddb951121f1d4fa5dc569c04e0bb8c113a))
* **ui:** keep a Markdown rendering true to its source ([9d8f9f6](https://github.com/xseman/pando/commit/9d8f9f636ee5f313cfe7855cd7284ef9b837df39))
* **ui:** keep a message written while another commit runs ([4d5f88b](https://github.com/xseman/pando/commit/4d5f88b32742a34c1a970c0c18eb3dfc3258f13a))
* **ui:** keep a restored draft unsaved until it is saved ([64a5044](https://github.com/xseman/pando/commit/64a5044b9274d5cd59809066bbf2425141d220d0))
* **ui:** keep a session's cursor inside its area ([0a66497](https://github.com/xseman/pando/commit/0a664973b4e91468d9a5526c30f61b0b83b49b7e))
* **ui:** keep boxes usable on a small screen ([23c7563](https://github.com/xseman/pando/commit/23c75636f2568a857fb6a3dbcc4916f40827a0e8))
* **ui:** keep no room for ◀ before the first tab ([5b8cd12](https://github.com/xseman/pando/commit/5b8cd1251659b9ec8899bdaa3f6d3e8687906004))
* **ui:** keep session tabs as far from the line at both ends ([02fd803](https://github.com/xseman/pando/commit/02fd803607a565e9faf9da11ffafbf99e0a89c6e))
* **ui:** keep Sessions still under the pointer and the keyboard ([5455e0e](https://github.com/xseman/pando/commit/5455e0e3f3d1962e4627196831f0ffbc852c37fd))
* **ui:** keep ten cells of a session's name in its tab ([ff99461](https://github.com/xseman/pando/commit/ff99461e2db2507e929d4458babf75ded1a40432))
* **ui:** keep the buttons beside the tabs whole in a narrow group ([0cde7c2](https://github.com/xseman/pando/commit/0cde7c28d111e5037d70a1fe1e9c3f76ea165e36))
* **ui:** keep the case of a match past ASCII ([95ad55b](https://github.com/xseman/pando/commit/95ad55b62e0bf3810f19bdbee15716a3566094a2))
* **ui:** keep the front tab when another one closes ([21d8ba8](https://github.com/xseman/pando/commit/21d8ba81df0ebead0b69244a7e4be26057274651))
* **ui:** keep the keyboard, the caret and the panel where they were left ([6d7018a](https://github.com/xseman/pando/commit/6d7018a177f07f4f217902e82efea915720f0b91))
* **ui:** keep the References out of an editor of one row ([0f09641](https://github.com/xseman/pando/commit/0f0964182a32723abe4253fbb9aebd4d5b700897))
* **ui:** keep the text, the line endings and the messages that got lost ([d0e84ab](https://github.com/xseman/pando/commit/d0e84abbeb9a2b3d7bcf1647b2a0a8ce2b272227))
* **ui:** keep the tint under half a wide character ([4fea06e](https://github.com/xseman/pando/commit/4fea06e2354042365527675e0e84a97fb258b4e9))
* **ui:** keep what is typed while a file loads ([10c1262](https://github.com/xseman/pando/commit/10c12628251715c97846852c08a12fe58756e176))
* **ui:** leave no tab hovered under a drag ([7599474](https://github.com/xseman/pando/commit/7599474ba114625adcdec33ab1fd142c2ca34607))
* **ui:** let the panel take all the width but 20 columns, keep it as dragged ([1dc3c4d](https://github.com/xseman/pando/commit/1dc3c4d6a2ac6f46214d9eeb111497920a9f0ba5))
* **ui:** mark no changes in a symlink's gutter ([f883706](https://github.com/xseman/pando/commit/f883706f07317ac1551023110c50eaa6ee93d057))
* **ui:** name chords in the hints of side by side Markdown ([3e01b05](https://github.com/xseman/pando/commit/3e01b05cbc91233fd91bd732d858904bb3c3c52a))
* **ui:** open the fold a reload puts the cursor's line in ([dcc7e24](https://github.com/xseman/pando/commit/dcc7e2487ce7d961c26c187d199cb0930a24c066))
* **ui:** pin the other heading in Sessions with nothing ([1a8a042](https://github.com/xseman/pando/commit/1a8a042a286279b1278beec5b36dbe1cb58e6b9e))
* **ui:** put a moved view ahead of the pages, name the side panels in Settings ([cf1ccb9](https://github.com/xseman/pando/commit/cf1ccb99a25534581976d87255c0dc9ae71a9003))
* **ui:** put the cursor, clicks and selections where the text is drawn ([90ad2d1](https://github.com/xseman/pando/commit/90ad2d120a75a40585f057e85cac52c5a4ff463f))
* **ui:** put the menu button in the first panel on screen ([a8ec6be](https://github.com/xseman/pando/commit/a8ec6be16ffd9b5a9ee297ef3d47dd3e210d56e8))
* **ui:** recolor the open file when its theme is set elsewhere ([f3b29c0](https://github.com/xseman/pando/commit/f3b29c0ebb05a00b4750b3d9602769142ebb1e6e))
* **ui:** redraw what esc lets go of over a session ([8fc6f56](https://github.com/xseman/pando/commit/8fc6f561532bb23c3d370fb31303be93360078ab))
* **ui:** replace only what the search matched ([15cfed6](https://github.com/xseman/pando/commit/15cfed6e7b3e4857765559f65106adc4f5a1d86f))
* **ui:** say how much of a long diff is left out ([ddb33a5](https://github.com/xseman/pando/commit/ddb33a54cc4e82a576f657191067f5733d6fd6c1))
* **ui:** say why a regex in Search is invalid ([6062b5b](https://github.com/xseman/pando/commit/6062b5bf6bae9d1a90bbac6c9d5a0ab910a8ee5f))
* **ui:** select a terminal's line past column 240 ([dde2917](https://github.com/xseman/pando/commit/dde2917657c4bd5df4c0db10fcf5f6686c634d30))
* **ui:** show a changed mode and name in a diff ([c284583](https://github.com/xseman/pando/commit/c28458343c766cb2d4a1ea6e92a2444dc0e66049))
* **ui:** show a tab's tip below the line under the tabs ([fdf18f7](https://github.com/xseman/pando/commit/fdf18f7521edb119c6be93b7c430e31e46a6cd53))
* **ui:** show every line of a file edited past 5000 lines ([8854423](https://github.com/xseman/pando/commit/8854423d73989dc81429db6fb10f5aafe35d0852))
* **ui:** show Search's tree switch and keep a blank after Settings' search key ([2ae0ca5](https://github.com/xseman/pando/commit/2ae0ca59f313a00b13c03be1db3199dc8f4f7b48))
* **ui:** show the end of a long value in a prompt ([5799289](https://github.com/xseman/pando/commit/5799289527daaee8ab4efe72bd2280b6d10919ac))
* **ui:** show the find widget in a narrow editor ([67b3119](https://github.com/xseman/pando/commit/67b3119955baa4f30910b676e1b63788db52fc54))
* **ui:** show the neighbour's screen when a terminal tab closes ([1e666ad](https://github.com/xseman/pando/commit/1e666adbecbbb1487c48d8dad12af253c268a4a3))
* **ui:** stage and discard only what the filter of Changes shows ([ef7030c](https://github.com/xseman/pando/commit/ef7030cd5b488e323b97b5dd121d3881d61d5d83))
* **ui:** step into another repository's diff without a crash ([31b7920](https://github.com/xseman/pando/commit/31b7920281de806f626fdd44c92b8331a2cb1787))
* **ui:** type in Search's files to exclude ([378fa2a](https://github.com/xseman/pando/commit/378fa2a8b800370b3f41fd7057a70eee01e44188))
* **ui:** underline a link by the width it has now ([3458314](https://github.com/xseman/pando/commit/3458314e905e889bf878b6831c7990e43db15e78))
* **ui:** underline Markdown links ([6cc85af](https://github.com/xseman/pando/commit/6cc85afd993fca59354920942b552e339ea209e0))
* **ui:** undo a word typed over a selection in one step ([8faa936](https://github.com/xseman/pando/commit/8faa936e1506b7bf6252552434b8659e3c556517))
* **ui:** write no doubled carriage returns into a CRLF file ([faae23d](https://github.com/xseman/pando/commit/faae23dd3b428ee605b0411a7b99cf485980859c))


### Performance Improvements

* **daemon:** find the prompt line without a regexp ([c7145e9](https://github.com/xseman/pando/commit/c7145e93a459537bbb6451e6b9d99da8a6c5316d))
* **daemon:** render only the lines that changed ([12615be](https://github.com/xseman/pando/commit/12615be9772e64d69a3d1d5d65073dc8fdb14d71))
* **git:** ask git less often and several things at once ([3e155ca](https://github.com/xseman/pando/commit/3e155caa96add0ee2281a751266187363f52b346))
* **proto:** write and read a screen in one pass ([e620661](https://github.com/xseman/pando/commit/e620661932d5b47b1ed81c0110589960718ea5d6))
* read the git status while a start waits for the daemon ([162f37b](https://github.com/xseman/pando/commit/162f37b60ba375679ed77348012670151c53a6ae))
* **ui:** check a filtered file for hidden folders last ([996341a](https://github.com/xseman/pando/commit/996341a0aab0179fc9f275f076fc8c6b035118fa))
* **ui:** collect the client's garbage half as often ([53ad0af](https://github.com/xseman/pando/commit/53ad0af881339465334d8501da7eab30a3abcec5))
* **ui:** copy the rows of found text once ([3cd371f](https://github.com/xseman/pando/commit/3cd371f254da1b109a8ccd2bf371de391d62acdd))
* **ui:** cut a row beside a box in one look ([d22608b](https://github.com/xseman/pando/commit/d22608b100366541df2b9762ffbcd1fa8903c130))
* **ui:** cut each file of a diff out once ([2effb06](https://github.com/xseman/pando/commit/2effb062c5a135db0ff6f525830ffd423469de53))
* **ui:** describe text with a sixteen-byte style ([8570da0](https://github.com/xseman/pando/commit/8570da020bc49545a511804f2642b45c2320f60e))
* **ui:** do not measure a line that has no problems ([032fbdb](https://github.com/xseman/pando/commit/032fbdb10e0001c179e9334ea8fea40ec0c3d7d4))
* **ui:** draw a limit's meter in two pieces ([6fd8f42](https://github.com/xseman/pando/commit/6fd8f4202eed6131915bdbda71c1a3b76082bfc9))
* **ui:** draw a row of text in one pass, and only when it changed ([83e5a6f](https://github.com/xseman/pando/commit/83e5a6f0271b554e7e57a48963219be82117f25a))
* **ui:** draw Files, Changes and Search from what changed ([944fb96](https://github.com/xseman/pando/commit/944fb96bd5dc8785033652ac95ab151c9274390a))
* **ui:** draw only the terminal a message changed ([fc80c36](https://github.com/xseman/pando/commit/fc80c3685d659eb5331e185c7cc608359f456c7d))
* **ui:** draw under a box only what its key changed ([315960a](https://github.com/xseman/pando/commit/315960a6ff20daadb8fc227378715c42181271aa))
* **ui:** find a diff's files by key when it reloads ([e6fd618](https://github.com/xseman/pando/commit/e6fd61861a8adf085164297311bd2cb792ff3961))
* **ui:** fit the rows of a panel once ([a6de64a](https://github.com/xseman/pando/commit/a6de64ab21c3adaa23d7996e6f3f6262ae66b445))
* **ui:** give the last frame again where no row differs ([63e6cdc](https://github.com/xseman/pando/commit/63e6cdcb5770cabc635c1dda3b965df5752a7c3a))
* **ui:** highlight by the part of a file an edit changes ([81a7e4a](https://github.com/xseman/pando/commit/81a7e4a2c893c81cc5a6677c6b50456db82818ed))
* **ui:** keep a buffer's text and words between keys ([1546547](https://github.com/xseman/pando/commit/15465473b8d5542fbb989d227ccdef07ce70323d))
* **ui:** keep a panel's rows and its tabs from the last frame ([3ff011a](https://github.com/xseman/pando/commit/3ff011a33a9219cf53621d06fe61fff8e0c47cf2))
* **ui:** keep a terminal's rows from screen to screen ([f9c85c7](https://github.com/xseman/pando/commit/f9c85c7c4a4b247d031e7c34cb15a45f0a043cf8))
* **ui:** keep Machines' rows while only the pointer moves ([d1bfaba](https://github.com/xseman/pando/commit/d1bfaba2181be78c82c4e9dcb97869bf03f9e9db))
* **ui:** keep Settings' rows from the last frame ([ea487e5](https://github.com/xseman/pando/commit/ea487e574ad8506c17087e3d23ed604f495b7f95))
* **ui:** keep the folder picker's folders and rows ([6536fed](https://github.com/xseman/pando/commit/6536fed3163db2d144e6f63a6ef8b623d2b56eaa))
* **ui:** keep the frame under a box for the mouse and the next menu ([32cd4b3](https://github.com/xseman/pando/commit/32cd4b3489ab3920df00f16fd09015c2cfc065e8))
* **ui:** lay out Markdown and code tokens in fewer allocations ([d928e85](https://github.com/xseman/pando/commit/d928e856da1c4c8d24409929d85c2dc967ad5f20))
* **ui:** lay out only the Markdown blocks around an edit ([e7ae6de](https://github.com/xseman/pando/commit/e7ae6de77f8a8220d21762360aa76d5828b47f59))
* **ui:** lay out only the typed line when the widest changes ([cd8cd92](https://github.com/xseman/pando/commit/cd8cd9269eb6ce2ff72eee0cfd8e35084b3722ae))
* **ui:** list Sessions without copying the sessions ([95d472a](https://github.com/xseman/pando/commit/95d472ab7b64f4b79f4ef128be1b23d82e20fc11))
* **ui:** list the lines a search found with fewer copies ([9391582](https://github.com/xseman/pando/commit/939158260d4c5678cf1245b3a75f22cd8cf17d96))
* **ui:** look for suggestions only in lines that can have them ([c798989](https://github.com/xseman/pando/commit/c7989893ea6e077622a21e6caec382ea2c571a99))
* **ui:** look for the words of a file once per word typed ([57d34fb](https://github.com/xseman/pando/commit/57d34fbdde27e9ae1475724452cf22c4164bf8e4))
* **ui:** make a name loose for the filter in one pass ([8bf7dcd](https://github.com/xseman/pando/commit/8bf7dcdaf4b0fd648621dcf656b7ffd6efc6d59d))
* **ui:** match quick open's files and draw a box's rows once ([74d090f](https://github.com/xseman/pando/commit/74d090f435d9abf80d214490933296f3f847a860))
* **ui:** measure every text with strWidth ([e4cfb93](https://github.com/xseman/pando/commit/e4cfb93c1f7d02a149b5fc957db04690ea2bf9a5))
* **ui:** read a row once and draw a divider where its line is ([f584c7f](https://github.com/xseman/pando/commit/f584c7fc94c16ffb5801cd3c176ad0d20a9a80e6))
* **ui:** read a row once for each side of a box ([c5e2c2a](https://github.com/xseman/pando/commit/c5e2c2a059dd69de6f11714d8faca70166f287b1))
* **ui:** read an account's limits once a draw of Usage ([4a587d2](https://github.com/xseman/pando/commit/4a587d2c156d84c7c61f897acfd6746946a9648a))
* **ui:** read ripgrep's matches without encoding/json ([a4d808c](https://github.com/xseman/pando/commit/a4d808c6ca38f4e44a464afe5e62de0f481587cf))
* **ui:** search again only the lines a session changed ([1bedbec](https://github.com/xseman/pando/commit/1bedbecd41b06b5a949e4379004b52baf9e1fb0f))
* **ui:** size a picker's rows once ([a761c80](https://github.com/xseman/pando/commit/a761c8017da2080350b90f504c7d5501c60df816))
* **ui:** undo only the lines it changes ([d4828cf](https://github.com/xseman/pando/commit/d4828cf9ca9e3c391ef23d4970d82268ca191eb7))
* **ui:** write code colors straight into the lines ([d889cc1](https://github.com/xseman/pando/commit/d889cc14053f829c70e61e36033f9eda2e6cee66))


### Documentation

* bring the merged fixes to the pages that own them ([0cf2381](https://github.com/xseman/pando/commit/0cf23811b1e4be21aaac5822e427860bd2892fc1))
* **code:** match comments and help to what the code does now ([3ff7fd5](https://github.com/xseman/pando/commit/3ff7fd5d7794ca57505f12057e14a1b8bd572c29))
* **demo:** record every GIF again for the simplified pando ([14c047e](https://github.com/xseman/pando/commit/14c047ebd569847dd09c8985e9faa203b18c25ba))
* **demo:** record the demos again after the side panel change ([f0e905d](https://github.com/xseman/pando/commit/f0e905d1a8f34c4014bd1ea2b981f50eabd56e5e))
* **demo:** record the demos in the light theme on a misty blue plate ([386b21d](https://github.com/xseman/pando/commit/386b21dc3dbdb32c5f7042c60a383a187174e775))
* **demo:** record usage.gif with Usage in the side panel ([c718fbd](https://github.com/xseman/pando/commit/c718fbd151a560f18a3a11da626af14d959d737a))
* **lsp:** put the comment of applyEdits back above it ([f37dd70](https://github.com/xseman/pando/commit/f37dd701ee79e33b5f87e9f88e88acc4c8eebc6d))
* match every page to the simplified pando ([af9f5b3](https://github.com/xseman/pando/commit/af9f5b37c498c486bcebba13c865b8b630650453))
* name the struct that is saved ([d883615](https://github.com/xseman/pando/commit/d883615ef006b50e9e05aa40216ce5eb8bb2713b))
* name what draws a row today ([b3581a3](https://github.com/xseman/pando/commit/b3581a3be7cf764204d8434bb2c61b475a4a3cbe))
* say how a row of the editor is drawn and kept ([6e1c52e](https://github.com/xseman/pando/commit/6e1c52e17ef8ed7ab8db56b92134a5c1c1e0bf23))
* say how edits are colored and Markdown laid out ([0706b07](https://github.com/xseman/pando/commit/0706b0748fe8560280319dc7812e194000cbe302))
* say how the daemon keeps a screen's text ([f966c06](https://github.com/xseman/pando/commit/f966c0602b9b5a89510040e1274da3d38aba86cc))
* say what a changed terminal draws ([a377a5e](https://github.com/xseman/pando/commit/a377a5ef4c56f9a76d616504e069796010f673ef))
* say when Files reads a folder again ([f2849c1](https://github.com/xseman/pando/commit/f2849c17b2052159dcf9586e9c1222c7bcf49419))
* say when Machines' rows are made anew ([8f384ec](https://github.com/xseman/pando/commit/8f384ec490a329b84b996662e05d720afcf83d78))
* say where the rows of a diff are cut out ([a4651b7](https://github.com/xseman/pando/commit/a4651b7cce563a54d0fefad80ec09c1539c0efe4))
* shorten every page, one fact in one place ([04e1cde](https://github.com/xseman/pando/commit/04e1cde5595ce749ea0f8e0d220d9cd5240b4ca5))
* **skill:** name sessions project_topic_detail ([0895cf5](https://github.com/xseman/pando/commit/0895cf594534269daefde804fb5efb2c3066c28a))
* split into user, internals and operations ([72bc883](https://github.com/xseman/pando/commit/72bc8830411cebbed2365422bb4b435dc993fedb))
* **usage:** say that a filter bounds what Changes stages ([35cb494](https://github.com/xseman/pando/commit/35cb494fdc33c07de48a15d583a6efc3b827c63d))


### Build System

* **demo:** wait for quick open's result before Enter ([1459610](https://github.com/xseman/pando/commit/14596102c8ef8ac5d23fd1edacbbe620b1fd771a))
* **deps:** bubbles v2.2.2 ([05391f5](https://github.com/xseman/pando/commit/05391f51a5d36f7de0e5dffd4444b4c8b80cfcdb))
* **deps:** bubbletea v2.4.1, cvt v1.0.1, ultraviolet fork onto upstream main ([5d706b6](https://github.com/xseman/pando/commit/5d706b654580e469adde031db8ac2d5fba2ccc72))
* **deps:** move to chroma v3 ([f4ecc6f](https://github.com/xseman/pando/commit/f4ecc6f0683bee48a509eb0e6c756a36c6ca7425))


### Maintenance

* **daemon:** keep what is saved and the agents' commands as structs ([d3be4c5](https://github.com/xseman/pando/commit/d3be4c5f3d792a191d28047d89b9bc4fb2825c9c))
* **daemon:** read a request's parameters in one place ([596f3de](https://github.com/xseman/pando/commit/596f3de7127d2d75df76b2bf70327b55607a3288))
* **daemon:** read the logs agents append to in one place ([9627a98](https://github.com/xseman/pando/commit/9627a98162f702749b4721a51adbce27f57cbad6))
* **deps:** goldmark 1.8.8 ([2a7f7ea](https://github.com/xseman/pando/commit/2a7f7eab925d43219ed5d0fc4bf6a859d87b0211))
* **deps:** take the forks a frame is drawn with ([bc1449e](https://github.com/xseman/pando/commit/bc1449e1a7fcd1cd351205029062493bb01a1eaf))
* drop eleven settings and keep what they default to ([299d59e](https://github.com/xseman/pando/commit/299d59e33e36cfd816cfcd735b11d208a8b51968))
* **git:** name a config line's value for what it is ([f9f4d15](https://github.com/xseman/pando/commit/f9f4d15f6f7d4d0222d95b3ebbcaca254bd5ba1b))
* **git:** run a command without output through one helper ([355c223](https://github.com/xseman/pando/commit/355c22322aa1857cb466e2ff45db0b0a6484fd36))
* **lsp:** ask about a position in one place ([c53effe](https://github.com/xseman/pando/commit/c53effeb56ab0525ec7ad6d12917278158219389))
* one fixed panel on the left ([0c72d2b](https://github.com/xseman/pando/commit/0c72d2bab149967cba51febb56a0a8a85a09e7a2))
* **ui:** build the settings with a value from two constructors ([21bce9b](https://github.com/xseman/pando/commit/21bce9babca008b89535b8dc4ad9a1fb2b290f48))
* **ui:** drop git blame from the status bar ([8b86eb1](https://github.com/xseman/pando/commit/8b86eb1c2960af8e0e0da9f241a48afcf4ea5ee4))
* **ui:** drop moving sessions and worktrees by hand in Sessions ([b101974](https://github.com/xseman/pando/commit/b101974542cd33c924bf690fe3ae3106c1aa451e))
* **ui:** drop replace from Search ([ae5f4ac](https://github.com/xseman/pando/commit/ae5f4ac4da5cd93de649d29358cc2389c6c0d570))
* **ui:** drop the indentation dialog ([75a2dc7](https://github.com/xseman/pando/commit/75a2dc79118de082bae1f77fd4846cfa4790ae99))
* **ui:** drop the panel's Output ([f132362](https://github.com/xseman/pando/commit/f132362ae934a271abce2a384e6139554dce8fd7))
* **ui:** drop the text effects and the animations setting ([89fec03](https://github.com/xseman/pando/commit/89fec031e06b7954affb774f133d30abb39b5db5))
* **ui:** drop what only the Settings box needed of a modal ([eac0cd7](https://github.com/xseman/pando/commit/eac0cd7930a771e50d21fa2a851e536aec73ac1c))
* **ui:** keep one table of characters and one test of a slice ([191dbad](https://github.com/xseman/pando/commit/191dbad32fbef0b77ebc64a81ecfa1848c9360cd))
* **ui:** make the path above a file plain text ([bf2863c](https://github.com/xseman/pando/commit/bf2863cd3e92c3e71a08f7e4b727591d343b7caa))
* **ui:** move the fuzzy matcher to match.go ([44b5127](https://github.com/xseman/pando/commit/44b51275cd82f8a08e2e78c54f4709cfac4d685b))
* **ui:** open a setting's values in a menu ([4bbd214](https://github.com/xseman/pando/commit/4bbd214291edad9e250859f412bd45172090789d))
* **ui:** place a setting's menu where its row comes to be ([afc6ff5](https://github.com/xseman/pando/commit/afc6ff50195e7bbf78a69488b776eea49c14d55c))
* **ui:** read the keys that move a selection in one place ([552a333](https://github.com/xseman/pando/commit/552a3338485f0dc2739636c9d14ca3f774cf0744))
* **ui:** step through conflicts as through changes ([a352d4d](https://github.com/xseman/pando/commit/a352d4d393c3b4f3195180838a1cd0ae59695e6f))


### Testing

* **daemon:** benchmark a screen from the output to the client ([809fe38](https://github.com/xseman/pando/commit/809fe38f5b0f8fd3bef2674f4c833af555dde73b))
* **daemon:** end the connection there is, not one that failed ([7431bd6](https://github.com/xseman/pando/commit/7431bd67dc9859f623fd8da81de39f5581551e57))
* **daemon:** expect the icons of a system with a Nerd Font ([b57fd79](https://github.com/xseman/pando/commit/b57fd79e90ff9a536c25bf4a5c98ddea710b67f1))
* **daemon:** keep the app that draws running until its image is read ([0dd5b9f](https://github.com/xseman/pando/commit/0dd5b9fecf843d3ad5d6ac45792f292e67f6e29e))
* **daemon:** leave the saving to Close, which does it ([6b92898](https://github.com/xseman/pando/commit/6b92898ac0146fe3f671646839070974349e627a))
* **daemon:** read a session's status under its lock ([595bb80](https://github.com/xseman/pando/commit/595bb80e441ba1c664fc4c888854ae6396cda981))
* **daemon:** write the programs the tests run through one helper ([ea11c6b](https://github.com/xseman/pando/commit/ea11c6b4273058d98555b2624d221cf65eb3991d))
* fuzz line staging, file names, keys and transcripts ([74f0f70](https://github.com/xseman/pando/commit/74f0f70961516a46218d6f3d28d17d7954eb6b01))
* **git:** leave names macOS cannot hold out of FuzzPaths ([3f03783](https://github.com/xseman/pando/commit/3f03783e56b25c97a178f5d63ac4e7bd68b13e36))
* **git:** stage lines under autocrlf and a clean filter ([f1ac658](https://github.com/xseman/pando/commit/f1ac658f2b3974d57610af97ca17de71be39f565))
* leave the opened file before q in the end-to-end test ([bb15d65](https://github.com/xseman/pando/commit/bb15d6518813191949d7d357855458c630eb4cec))
* share the setup several tests repeated ([7922f4a](https://github.com/xseman/pando/commit/7922f4ac3b6458e2b709eece57033e7f668cbb9a))
* **ui:** benchmark a scroll in the frame, and a cursor in one of four groups ([f758388](https://github.com/xseman/pando/commit/f75838800e927cb8689e1209606990d1350df4d2))
* **ui:** benchmark a session's terminal as it streams ([cee56b6](https://github.com/xseman/pando/commit/cee56b63ca5222a27c501bc1ef66dd0befc36cd2))
* **ui:** benchmark highlighting per language, typing and diffs ([07b6f5a](https://github.com/xseman/pando/commit/07b6f5af2cc4596c22f8f5d8ac2d1b5831768b59))
* **ui:** benchmark Sessions, Usage and Machines ([aa27dc4](https://github.com/xseman/pando/commit/aa27dc477072a3e68968cf10e62efaa2580a78ce))
* **ui:** benchmark the editor, long lines, diffs and the quick diff ([fed068d](https://github.com/xseman/pando/commit/fed068dea5c24d9556dff741fd468cdf37b3bc16))
* **ui:** call a method the plain way ([834f09f](https://github.com/xseman/pando/commit/834f09fedf71de877aa5ae730f5d0b89b8109ede))
* **ui:** check a terminal keeps ctrl+shift+t, space the status tests for lint ([a6e09d9](https://github.com/xseman/pando/commit/a6e09d9d99f9490116e69b232588849b43a6248e))
* **ui:** cut a tab wider than the strip ([674ef04](https://github.com/xseman/pando/commit/674ef04adee1a88b412bff136edb386642b6b55a))
* **ui:** find an agent to resume on a machine with none installed ([2a6eae6](https://github.com/xseman/pando/commit/2a6eae60064a4f764192c0bec0ccd3abbccdd0fe))
* **ui:** fuzz edits, inputs, search and overlays ([12323e8](https://github.com/xseman/pando/commit/12323e81458918a2c2e5e4ebc1488bfb058e5a82))
* **ui:** hold every frame of the chaos test to a fresh one ([1e064bc](https://github.com/xseman/pando/commit/1e064bceff73c22f81283c9b470599d6e851a5a6))
* **ui:** lower the allocation budgets to what a frame takes now ([00ffc9f](https://github.com/xseman/pando/commit/00ffc9fd0a3b18bce27669a623ff239843d97e14))
* **ui:** open the daemon's socket of a test in one place ([92883c4](https://github.com/xseman/pando/commit/92883c4d6dad1862de9f44ba90d233b0e6cdc0c6))
* **ui:** sort the branches a test compares ([84778bd](https://github.com/xseman/pando/commit/84778bd6d9ed7278d8a5e821342c45c87b732ea1))
* **ui:** take an unsaved tab's mark as it was when a drag began ([2709147](https://github.com/xseman/pando/commit/27091470a842631553d426e5379062905fdd81b1))
* **ui:** write rg's events as rg does ([b6c28ae](https://github.com/xseman/pando/commit/b6c28ae8bef0a8c743a741a3f58fd8155ed2414c))

## [0.19.0](https://github.com/xseman/pando/compare/v0.18.0...v0.19.0) (2026-12-20)


### Features

* flag a session to come back to ([82d6245](https://github.com/xseman/pando/commit/82d6245af5d80616003f8f96e11d590da49a7bad))
* **ui:** hang a worktree made from another one under it in Sessions ([7111218](https://github.com/xseman/pando/commit/7111218efdc54b5915a7cca30bad585bd4ee3dad))
* **ui:** open Settings as a centered modal ([946fb2d](https://github.com/xseman/pando/commit/946fb2ddba1a0502ccee7caea14e7224adc0e7bf))
* **ui:** reverse a Usage sort picked again ([c619260](https://github.com/xseman/pando/commit/c619260b5145d4f22da1358a4dd11e84aac1e552))
* **ui:** search Settings ([e9c9a87](https://github.com/xseman/pando/commit/e9c9a87095f6da027742defa28097dbdf394c22f))
* **ui:** sort Usage by room, recent use or soonest reset ([17c928a](https://github.com/xseman/pando/commit/17c928af0501785a9b1106a67503bf4101ab208d))


### Bug Fixes

* **ui:** rank the file a dotted query names first ([c1ba264](https://github.com/xseman/pando/commit/c1ba2647fdfbd0b1b177d96f57717b3de8bb1ebc))


### Documentation

* **demo:** put the GIFs on an apricot to coral gradient ([c7c469b](https://github.com/xseman/pando/commit/c7c469bc2a01f2297d0525bb9a512eb10c04e8e2))
* **demo:** record the demos in the dark theme ([06c14da](https://github.com/xseman/pando/commit/06c14da1c882d585a23c46b11c9a5ac6ad2c9cc2))


### Build System

* **demo:** record every tape at once ([ac5acb2](https://github.com/xseman/pando/commit/ac5acb235d56127f85092abf1a97c6c858eabd14))
* **demo:** record with vhs v2 ([#38](https://github.com/xseman/pando/issues/38)) ([49eaa36](https://github.com/xseman/pando/commit/49eaa3638d509a7f9ea472ec72df415bb357cadd))

## [0.18.0](https://github.com/xseman/pando/compare/v0.17.0...v0.18.0) (2026-12-18)


### ⚠ BREAKING CHANGES

* **ui:** The Customizations tab beside Sessions is gone.

### Features

* **daemon:** host files, upload limit and pando update over ssh ([c6b7f40](https://github.com/xseman/pando/commit/c6b7f406d21b175ec54a910a9177adc00703c6e2))
* draw a session's kitty images in the TUI ([616bab7](https://github.com/xseman/pando/commit/616bab75ee6027dfaad56211611b8f24096798e4))
* move sessions between machines over ssh ([#32](https://github.com/xseman/pando/issues/32)) ([e44c8f8](https://github.com/xseman/pando/commit/e44c8f8d9dca813e7b3751758aef934b8a8dbe45))
* **ui:** draw an image file in the editor with kitty graphics ([ff6c939](https://github.com/xseman/pando/commit/ff6c939fab89e3cb905050435ce24662613f4e4d))
* **ui:** drop the Customizations tab ([8ab0b6f](https://github.com/xseman/pando/commit/8ab0b6f332b80ea0d0d326b835fe5b0a4a619def))
* **ui:** find text across separators in quick open ([cfe536e](https://github.com/xseman/pando/commit/cfe536edabedec6af154090245aad2fa8956fd89))
* **ui:** fold a pinned project in place ([ed203ee](https://github.com/xseman/pando/commit/ed203ee5149a6c9240c4d430bccb5219685afd56))
* **ui:** follow or copy a session's link from a right click ([0d9fac4](https://github.com/xseman/pando/commit/0d9fac4daccec6ecdbf239e183e26913a70ceea5))
* **ui:** frame the editor group under the pointer ([00d13a4](https://github.com/xseman/pando/commit/00d13a4b3605625170f16b39ca52465000663410))
* **ui:** keep machine names whole in Machines ([#36](https://github.com/xseman/pando/issues/36)) ([c73db18](https://github.com/xseman/pando/commit/c73db1806c5ea983685acd2719a696e17ea689e9))
* **ui:** let a separator in a fuzzy query match any or none ([ef04efd](https://github.com/xseman/pando/commit/ef04efda9387dae43941791842325e228d3f0107))
* **ui:** list commits by message and age ([#35](https://github.com/xseman/pando/issues/35)) ([6ee07e7](https://github.com/xseman/pando/commit/6ee07e72aabb9b3c24f2b5f83de676d68d3af0eb))
* **ui:** list the settings keys on the welcome screen ([042e384](https://github.com/xseman/pando/commit/042e384a94fbc98d18e711f261fbbcabfe67a788))
* **ui:** Machines in the side column, host files in the Explorer ([c99e237](https://github.com/xseman/pando/commit/c99e237bfad21f479be19b676cef78eb0641e066))
* **ui:** one Projects caption over the rest, used last first ([18eac49](https://github.com/xseman/pando/commit/18eac49b11341bec6043766a531d2af30a51847f))
* **ui:** open a file by its full path from quick open ([3f04367](https://github.com/xseman/pando/commit/3f04367ab0688ec6270a3862293eae87f1e03b94))
* **ui:** open links and files from a session beside it ([ea7ecf7](https://github.com/xseman/pando/commit/ea7ecf7c2f36f162ab567b56bec18206ce603270))
* **ui:** quieter Sessions, the name first ([#33](https://github.com/xseman/pando/issues/33)) ([529be14](https://github.com/xseman/pando/commit/529be1479458e8ff0d8e5843ec7e263ed697ca68))
* **ui:** render HTML in the Markdown preview ([5c82dca](https://github.com/xseman/pando/commit/5c82dca665474c95f738bab98cb73e9767c8fd35))
* **ui:** rule profiles apart in the picker as Usage does ([a9940d2](https://github.com/xseman/pando/commit/a9940d21b0fdfe9591539df5094ff929fe32486e))
* **ui:** select several rows in the Explorer ([a7bf982](https://github.com/xseman/pando/commit/a7bf982fcf13b7e558958e539bc8333db06b8c25))
* **ui:** show the whole match in Search ([#34](https://github.com/xseman/pando/issues/34)) ([f80798b](https://github.com/xseman/pando/commit/f80798bc9e84ecb2620ffd601ca6c9c3bdd60204))


### Bug Fixes

* **daemon:** draw kitty images whose cells the app sets itself ([0056b5c](https://github.com/xseman/pando/commit/0056b5c86c06b31af34cdbcf88c386ba80d030d3))
* **daemon:** keep a claude conversation's history on a move back to a profile ([b79c70d](https://github.com/xseman/pando/commit/b79c70d97c0e46aa2adaef54084040f252c142ff))
* **daemon:** send the mouse in pixels to an app that asked for them ([6942cf3](https://github.com/xseman/pando/commit/6942cf31b524aa4f240819745a74ad9168773a2d))
* **ui:** find sessions whatever separator the query puts in a word ([1066130](https://github.com/xseman/pando/commit/1066130fe906229f6a28321ad26cc7d1b40346d3))
* **ui:** show no working glyph on a browser's tab ([c6f718b](https://github.com/xseman/pando/commit/c6f718bd0bf6d841c56b660f87838223dc5c3c89))


### Performance Improvements

* **ui:** send session images to the terminal as files, one passthrough a frame ([0b22d25](https://github.com/xseman/pando/commit/0b22d25decb506a0499b556dc147a22f8bbb0b8d))


### Documentation

* **readme:** drop the shields.io badges ([51a81ac](https://github.com/xseman/pando/commit/51a81acf7c7810e58902525e0dca805b2e524990))
* **skill:** open a page a person fills in as a session ([a161f3f](https://github.com/xseman/pando/commit/a161f3ffda1806f08d213dd700e9eadd91e0ff1a))


### Build System

* **deps:** bubbletea v2.3.0, and cvt in place of the x/vt fork ([878c8f9](https://github.com/xseman/pando/commit/878c8f9bbc719a6e57d8d50604684adda47b7af6))

## [0.17.0](https://github.com/xseman/pando/compare/v0.16.0...v0.17.0) (2026-12-09)


### ⚠ BREAKING CHANGES

* **ui:** The activity_bar setting and the hidden side's rail are gone.
* **ui:** Sessions no longer pins single sessions or shows a Pinned pane.
* **ui:** 1, 2, 3, 4, 5, 6 and 7 no longer show a view or toggle the panel.
* The Databases view, the GitHub view, vim_mode and saved prompts are gone.

### Features

* **ui:** color code on dark as calmly as on light ([8c96f14](https://github.com/xseman/pando/commit/8c96f14bd030ea17f98dd44abb528d52db72bdfe))
* **ui:** color the letters a query matched with list_highlight ([0fe13bf](https://github.com/xseman/pando/commit/0fe13bf61a99d3e21a67fba3ad27cd932d5c2890))
* **ui:** cut the active tab out of a band over the frame's top edge ([7269cc3](https://github.com/xseman/pando/commit/7269cc3aea3ea7b6a07a3e5cc76737712d4022f6))
* **ui:** draw pins and the checkout's chip in the text color ([ea5b127](https://github.com/xseman/pando/commit/ea5b1273c6ab91a23e9f35d9123b92ee1a096899))
* **ui:** draw session states with glyphs JetBrains Mono has ([75aa452](https://github.com/xseman/pando/commit/75aa4521f8dff1bb9d5586ff338a68fd9c184b8a))
* **ui:** drop the number keys that show views ([684f319](https://github.com/xseman/pando/commit/684f3198a7fc3dbdca9eafe69973961f9e0d0c72))
* **ui:** edit a modal's input as a file ([fc89769](https://github.com/xseman/pando/commit/fc897695722a0421b3f52e5281a83331386c279e))
* **ui:** edit every one-line text box as a file ([3d274db](https://github.com/xseman/pando/commit/3d274dbb7955ef1bc0832d788ea951082f8c521f))
* **ui:** hide a sidebar whole, its toggle at the editor strip's end ([aafefb7](https://github.com/xseman/pando/commit/aafefb7af2eec7f994b56fa2aca80a1a3c87f884))
* **ui:** open a session's Move to Profile button as a dropdown ([96c12b4](https://github.com/xseman/pando/commit/96c12b470bfe2478d248788c8e2e8e4ef0ca59db))
* **ui:** pin a project from a button on its row ([1056986](https://github.com/xseman/pando/commit/10569868f4c219da5398be10bc8d71d87111bef1))
* **ui:** pin projects only, without a Pinned pane ([853e884](https://github.com/xseman/pando/commit/853e8849552b76073a51026353c5398adecf1707))
* **ui:** rank quick open All's groups by how well they hold the query ([3508827](https://github.com/xseman/pando/commit/35088275d0afaa7462b4dd61c8dc22a883ecc729))


### Bug Fixes

* **ui:** darken the light theme's borders a shade ([7c4307d](https://github.com/xseman/pando/commit/7c4307d72309d58f6d79c8494a7e63b7a241f3cd))
* **ui:** give the dark theme the light theme's quiet chrome ([864cfd2](https://github.com/xseman/pando/commit/864cfd21944ec65bb3476af88227638b7ce584f5))
* **ui:** lift the side activity bar's icons to the top row ([bced73e](https://github.com/xseman/pando/commit/bced73ee04deece93a3f33497d5979adbd16fbb9))


### Documentation

* **demo:** record the demos again ([77984f4](https://github.com/xseman/pando/commit/77984f4ec00c1da97ba0b24fae9633ba1cb9e1e9))


### Maintenance

* remove the Databases and GitHub views, vim mode and saved prompts ([af36afd](https://github.com/xseman/pando/commit/af36afd7df3e459d2321e0ed17d247b2eb161d67))


### Testing

* **e2e:** skip the open chip's mark when finding activity bar icons ([6898866](https://github.com/xseman/pando/commit/68988660c7f654f49e8e13707c1b46f64067f8d6))
* **e2e:** skip the open chip's tile when finding activity bar icons ([c42051b](https://github.com/xseman/pando/commit/c42051bf551aed7f6bb037a6ab077aad7a98cafe))

## [0.16.0](https://github.com/xseman/pando/compare/v0.15.0...v0.16.0) (2026-12-08)


### Features

* **ui:** draw the editor tabs as VS Code's ([f104782](https://github.com/xseman/pando/commit/f104782e64b91e8d401cd365182a4511c36662c1))
* **ui:** draw the light theme's chrome in ink ([243ad47](https://github.com/xseman/pando/commit/243ad472e34fac199bd4981073dfb46a5bd68183))
* **ui:** draw the rule under the editor strip heavy ([5ffd13b](https://github.com/xseman/pando/commit/5ffd13b5f1193d3c084151a82cca868dcac9467d))
* **ui:** draw the side activity bar as VS Code's ([7b4d325](https://github.com/xseman/pando/commit/7b4d325ff1893b6c3013342aad64ecec17fcb1fc))
* **ui:** group Usage by account, windows together ([ad689fd](https://github.com/xseman/pando/commit/ad689fd95608c5befecc9b93bad094084d3df30b))
* **ui:** leave a blank between two accounts in Usage ([95ac386](https://github.com/xseman/pando/commit/95ac386347fae06dce4876ceb1e11721e96f652b))
* **ui:** move a session to another profile from its row ([9c4ac59](https://github.com/xseman/pando/commit/9c4ac596a698b27c9147283a7001f8c809f9866b))
* **ui:** put the active editor tab on a plate ([32c9f86](https://github.com/xseman/pando/commit/32c9f86e412dea9b87e9555b19fb4a49aca90f0f))
* **ui:** rule off the accounts in Usage with a dashed line ([9cf08f5](https://github.com/xseman/pando/commit/9cf08f5ecb316e5883d80c4e5bc1f603d9a00446))


### Bug Fixes

* **daemon:** keep a woken session's name until its agent is back ([f280b7c](https://github.com/xseman/pando/commit/f280b7c873dc3beaa76e35ca499b38bb6e94b833))
* **daemon:** name a seen config by its directory when a profile has its name ([3513e83](https://github.com/xseman/pando/commit/3513e835cfcd1bb81cfde0f75ded896014b1d626))
* **daemon:** read a moved conversation's transcript in its new profile ([b0540b3](https://github.com/xseman/pando/commit/b0540b305d1d361504b8dd3de988d0fe9416dfa2))
* **daemon:** tell the job claude agents shows from its title ([a3a5d9a](https://github.com/xseman/pando/commit/a3a5d9a0754fe54c9af87ffc11523f46ca603d3e))
* **demo:** walk past the default's 7d row to work in usage.tape ([44341ce](https://github.com/xseman/pando/commit/44341ceffae3dc3cddac70c335d5fd4251b1eb4c))
* **ui:** carry a tab's tint up to the active tab's hairline ([b00ad93](https://github.com/xseman/pando/commit/b00ad93218f221a08a3e17bf2998f1dbda356107))
* **ui:** darken the light theme's hairlines a shade ([1d2a81b](https://github.com/xseman/pando/commit/1d2a81b289d7d3a68c01a87ae5ad8addf6785553))
* **ui:** draw a session's glyph white on the tab plate ([65ecfbb](https://github.com/xseman/pando/commit/65ecfbb18dde01e8e4c99759515e90a196175bb2))
* **ui:** rule off Usage accounts a cell in from either side ([d55fc33](https://github.com/xseman/pando/commit/d55fc3361742e647ea59532fe29e2010c7b0f3b0))


### Documentation

* **demo:** re-record the GIFs for the light theme ([e99782c](https://github.com/xseman/pando/commit/e99782cc39da4ea8283417550476febdcb2692b8))
* **readme:** features in a two-column table, laid out like orca ([aa933c9](https://github.com/xseman/pando/commit/aa933c9d9f0f77710bef56ad4f38b59f1eda3b9c))

## [0.15.0](https://github.com/xseman/pando/compare/v0.14.0...v0.15.0) (2026-12-02)


### Features

* **daemon:** keep a session asleep while its agent is not installed ([98f8882](https://github.com/xseman/pando/commit/98f8882cda331265720ba614cd4a95e0ea30f803))
* **daemon:** keep a session awake while its input holds a draft ([0a41e33](https://github.com/xseman/pando/commit/0a41e33f0c60886f782d25f62975adf430d3c92e))
* **daemon:** list an agent a session's shell command runs as a subagent ([0347bd1](https://github.com/xseman/pando/commit/0347bd1d5b9145741dd5e1c3114c5f2f22f88e76))
* **daemon:** read agy's Gemini pool from its model list ([cb5f3f5](https://github.com/xseman/pando/commit/cb5f3f58a481fcb806b170550a83042ec64baec9))
* **daemon:** read grok's and agy's screen ([3a8bb0b](https://github.com/xseman/pando/commit/3a8bb0bccb509a1d15471a25d5df420a880753f4))
* **daemon:** resume grok and agy sessions ([afc2c99](https://github.com/xseman/pando/commit/afc2c9907de76ed3676bbbab6301598bc07512fe))
* mark a claude session stopped at a plan limit ([f8692ce](https://github.com/xseman/pando/commit/f8692ce2ff5a82bb80221b4f56c5b5f9164655b4))
* name a claude session's permission mode when not its profile's ([75a4b68](https://github.com/xseman/pando/commit/75a4b682b10ff70266ca44dd01a6991b1d7adf94))
* rename a profile in Usage ([6dcfeb3](https://github.com/xseman/pando/commit/6dcfeb3d6a7fc6f3498e22d68ba5e61906a0dbda))
* show only a profile's first letter with profile_initial ([7fa0c88](https://github.com/xseman/pando/commit/7fa0c885ae7e4d97f53c6c300d900d9c7b3dc3de))
* **ui:** drag Sessions rows without moving the tree ([aa09e86](https://github.com/xseman/pando/commit/aa09e862b3b8f5a1af57db59c41662e0820a35cf))
* **ui:** drag Usage accounts without moving the rows ([8abc923](https://github.com/xseman/pando/commit/8abc923ccfac6df7ac1ef149dc7f495e7b3afa6b))
* **ui:** draw every agent's limits alike in Usage ([bafdb58](https://github.com/xseman/pando/commit/bafdb58745b09610d97ea8b9d7da512ab2479093))
* **ui:** draw limit meters as a line ([843f957](https://github.com/xseman/pando/commit/843f957bbcdb8518393bc6004b84e5b357a8612a))
* **ui:** group Usage by limit window ([419c8ac](https://github.com/xseman/pando/commit/419c8ace53f6a5ae0d3c15e590a70dc47f8d9058))
* **ui:** keep Usage's sort over a restart ([5376e06](https://github.com/xseman/pando/commit/5376e064cac01cde7e1c229340b448bb87dca2b1))
* **ui:** list recent sessions first in quick open and set its projects apart ([c4f81d6](https://github.com/xseman/pando/commit/c4f81d6d0418a241221de724cd79640309e5df7d))
* **ui:** mark a paused account by its name over its last limits ([0e130f6](https://github.com/xseman/pando/commit/0e130f60366b2e6e9da8203319668b38536e85b8))
* **ui:** name a session's agent and profile in its tip ([6b7fceb](https://github.com/xseman/pando/commit/6b7fcebef2aee0b054e19da7d299ca8a103c9d42))
* **ui:** name a session's default profile in the profile column ([7796898](https://github.com/xseman/pando/commit/77968988a12174b35ac8415a8d725e2e78cf533b))
* **ui:** name a session's profile in its color before its name ([6066501](https://github.com/xseman/pando/commit/60665012517ca4e27c2a8c34118758498d0cac74))
* **ui:** name the agent and profile in a subagent's tip too ([54bc359](https://github.com/xseman/pando/commit/54bc3594578dee6ffdc7bbef706ba60abb9f5d42))
* **ui:** reorder agents in Usage by drag and alt+shift+up/down ([e3c7a0f](https://github.com/xseman/pando/commit/e3c7a0f774b50c6c6df80e768e726db87aee47ca))
* **ui:** show a session's profile on a chip after its name ([3a905ff](https://github.com/xseman/pando/commit/3a905ff0df1722a1d6f3223b3f0300b9eeecfda1))
* **ui:** sort Usage windows by use ([2d6c48e](https://github.com/xseman/pando/commit/2d6c48e0d84eb06f3cc405d5110efbbd1ed2270d))


### Bug Fixes

* **daemon:** count grok's bash -O extglob -c as a shell command ([dd095ee](https://github.com/xseman/pando/commit/dd095ee35f85db5a9bab2db3fb7759914f3fb67b))
* **daemon:** date a moved conversation's limit by its transcript link ([2328cb2](https://github.com/xseman/pando/commit/2328cb21c624795f3752e236d1436405007fdf3e))
* **daemon:** drop agy's "Models" from a pool's name in either case ([7bd6a2b](https://github.com/xseman/pando/commit/7bd6a2b43dee1c713b0b7e46fe3ab21968feba58))
* **daemon:** drop the plan limit a session's old profile hit ([a7980c0](https://github.com/xseman/pando/commit/a7980c00f809e60386a3348a4a45ca47c97d9208))
* **daemon:** keep agy running while its subagent's command runs ([69b73e5](https://github.com/xseman/pando/commit/69b73e576b81574e811a2e7fd1a7e1e0e80d7bc4))
* **daemon:** keep the resume of an agent that exits with an error ([da4f623](https://github.com/xseman/pando/commit/da4f623ae70d2c82f67456ff8a4c23aa34e15368))
* **daemon:** read no usage.json written before Pool split from Model ([2096dc6](https://github.com/xseman/pando/commit/2096dc6ac925f175de189c2ea5939629c065e64a))
* **ui:** keep a paused account's last limits in Usage ([60527fb](https://github.com/xseman/pando/commit/60527fbc2100b16a0f83894434fe929d6e3b4fdf))
* **ui:** list agy's skills from ~/.gemini and ~/.agents ([3002eeb](https://github.com/xseman/pando/commit/3002eeb18a71fbe8cfe7c2e3761a6a4a45b45a6e))


### Documentation

* **demo:** re-record the GIFs with a narrower margin ([abbda03](https://github.com/xseman/pando/commit/abbda03cb3ca44df9276eeb8c71689c931d53027))
* **readme:** sections per feature, laid out like strata-files ([97d4548](https://github.com/xseman/pando/commit/97d45483f1c09ace00defef447e31f1509e8e89a))


### Build System

* **deps:** bump x/vt to v0.1.1 and rebase the fork pin onto it ([18d52b2](https://github.com/xseman/pando/commit/18d52b25a507ef6af2c5ee6ee4f44d4aabf95efc))


### Maintenance

* **release:** publish the release after its assets are attached ([#28](https://github.com/xseman/pando/issues/28)) ([5018716](https://github.com/xseman/pando/commit/5018716b376a8bd325ca8169872745928ad89888))
* **ui:** tint a color by any share, not only a tab's 7% ([e87557d](https://github.com/xseman/pando/commit/e87557df8cd4f4000d52421c880e715390261489))


### Testing

* **git:** keep the user's git config out of the tests ([529bbbd](https://github.com/xseman/pando/commit/529bbbd9871a9537b7f8a0370d5b810a8d014da1))

## [0.14.0](https://github.com/xseman/pando/compare/v0.13.0...v0.14.0) (2026-11-24)


### Features

* **ui:** draw each profile in the picker as Usage does ([a30ca19](https://github.com/xseman/pando/commit/a30ca19697924a43568623f7b50833f3e7cf1de3))
* **ui:** let a picker item span more rows ([fa90482](https://github.com/xseman/pando/commit/fa90482d02f1887b40c911ec5aaac5469cbcfd6d))
* **ui:** profile picker as a table of windows ([3476f3e](https://github.com/xseman/pando/commit/3476f3ef02b263bffb045f7d6ef95e4a82b4c5bc))
* **ui:** put the session on screen on a plate in the accent ([8b2d4bb](https://github.com/xseman/pando/commit/8b2d4bb82119fb6b21c7c27f9a094271dc160325))
* **ui:** reorder profiles in Usage by drag and alt+up/down ([10e1c83](https://github.com/xseman/pando/commit/10e1c83754b18c771a4275542ccab8aa3f2dfe21))
* **ui:** Usage names beside limits, banded meters, ● in the picker ([c184731](https://github.com/xseman/pando/commit/c1847311880301672a2a3c49aeba6242705e7d17))


### Bug Fixes

* **ui:** close a session at once, without the dissolve ([c6d8499](https://github.com/xseman/pando/commit/c6d84996038685d4d069ef70f9d2b22511cf11d4))
* **ui:** keep the profile picker's window rule unbroken ([9403cba](https://github.com/xseman/pando/commit/9403cba02affce897e027b66e13326951b6cffc7))
* **ui:** raise a row's hover button clear of the row's shade ([36c1a78](https://github.com/xseman/pando/commit/36c1a780341c1992c013a07c150b0a4cab70ffcf))
* **usage:** measure an account by the limits every model draws from ([f4236b0](https://github.com/xseman/pando/commit/f4236b0ba5fde8593b7d413b2a790a01a55ab37e))


### Documentation

* **skill:** let an agent close its own session when asked ([c7f2b63](https://github.com/xseman/pando/commit/c7f2b636c5b0da3e2f2b90956b5046c04706d146))


### Maintenance

* **ui:** drop windowLimit's unused found result ([c213ca0](https://github.com/xseman/pando/commit/c213ca0ace05523890805f9d7f15c96bbeb43332))

## [0.13.0](https://github.com/xseman/pando/compare/v0.12.0...v0.13.0) (2026-11-23)


### Features

* **cli:** session profile moves a session by profile name ([1434724](https://github.com/xseman/pando/commit/14347244c055f8f6115d9ffa7120c1fe4c961356))
* **daemon:** model and effort of a claude session and its subagents ([1fda86e](https://github.com/xseman/pando/commit/1fda86e19f47234d4e6903e927fa646ed5c33d0a))
* **daemon:** model and effort of codex and grok sessions ([a554ee7](https://github.com/xseman/pando/commit/a554ee793cf6d3aa5fa37db9d456b4a73f58f08f))
* **daemon:** model and effort of copilot, agy and gemini sessions ([1838a86](https://github.com/xseman/pando/commit/1838a86b844e8be430eb764f957746461a41b195))
* **daemon:** plan limits of agy, copilot and grok ([be77196](https://github.com/xseman/pando/commit/be77196d565dbed78d9fb05b0f30effe844dc15d))
* **daemon:** session.profile by profile name, with text to submit ([5870e05](https://github.com/xseman/pando/commit/5870e0540f6ec5e685c9bc98185c7f53501dcb3e))
* **daemon:** the recurring jobs a session's agent set up, under its row ([cd58c89](https://github.com/xseman/pando/commit/cd58c89f8f27a2b4fd73246987a302a3d9a48bcd))
* **ui:** a column per limit window in the profile picker ([79d4e76](https://github.com/xseman/pando/commit/79d4e767b0426c00a05432483615316a019a4552))
* **ui:** a line under each session saying where it runs, by State ([f1db725](https://github.com/xseman/pando/commit/f1db725205ada3ef49e5a1f77c7cb4d64388ad64))
* **ui:** a session's and a subagent's tip names its model and effort ([90d095e](https://github.com/xseman/pando/commit/90d095ecbe05a2f0bcfe2e3640c3406435553e91))
* **ui:** group sessions by project, each saying its worktree ([4170331](https://github.com/xseman/pando/commit/4170331455e397725aed2a29c8f5d77ace2c4a62))
* **ui:** profile picker in columns, Usage meters in blocks ([1c02eb0](https://github.com/xseman/pando/commit/1c02eb03fc8774d2c4862d4076d71a63e9b7a2bb))
* **ui:** show a session between the runs of a recurring job as watch ([afba4c2](https://github.com/xseman/pando/commit/afba4c2fc99a07dca1421730506ff386c12a3886))
* **ui:** tint the row of a session that needs you, grey the ones asleep ([591d390](https://github.com/xseman/pando/commit/591d390f17739b2158bfd466e9419a186dcd429e))


### Bug Fixes

* **cli:** help lists session.profile and the usage methods ([6db5e8e](https://github.com/xseman/pando/commit/6db5e8ebc4c15a6aa0e0c8cdb4383ad5bb6e297f))
* **daemon:** keep a session with a recurring job awake ([4d47ac0](https://github.com/xseman/pando/commit/4d47ac0353c884225edfb1cacf980b9c6d402072))
* **demo:** keep the machine's sign-ins out of usage.gif ([e512fdb](https://github.com/xseman/pando/commit/e512fdb56c3ef1ce83fa658be45b16d5bc47e449))
* **ui:** indent guides no longer freeze on a deeply indented line ([d5d2fc4](https://github.com/xseman/pando/commit/d5d2fc4bc78c5f950c1cda4022d82719c1f9ee8a))


### Documentation

* **agents:** an agent's own data is keyed by harness ([b8594d7](https://github.com/xseman/pando/commit/b8594d7d12f3a9f45e63f7370cd8d92eb5986b20))
* **demo:** re-record the GIFs that show Sessions and Usage ([11ca539](https://github.com/xseman/pando/commit/11ca53931656bb3d7820a6e8d5edbf1a17829962))
* **readme:** drop the License section, Related as a short list ([a457664](https://github.com/xseman/pando/commit/a457664323bee5a625c330df36d2e11dac3f36d6))
* **readme:** shorter Features ([2f40ca5](https://github.com/xseman/pando/commit/2f40ca56d0ef9b7ad057188a60f01597da4cc73e))
* where each agent's model and effort are read from ([e1c68f2](https://github.com/xseman/pando/commit/e1c68f2d3f00a215a003c3e285734c1b0ec62e33))


### Testing

* **ui:** find a bare project by its name and branch ([673be3f](https://github.com/xseman/pando/commit/673be3fdbcc3d7f11de86cb56bc13d1f45af62a6))

## [0.12.0](https://github.com/xseman/pando/compare/v0.11.0...v0.12.0) (2026-11-12)


### Features

* **daemon:** an agent's other configs found by its account file ([58ec0ec](https://github.com/xseman/pando/commit/58ec0eca666829431f7df54d63df06e54e4bd10f))
* **ui:** Usage tab spaced out, agent marks and the cursor on an account ([25e7f3d](https://github.com/xseman/pando/commit/25e7f3d97de4fa34ccf3a431ad0c61f4fcd81274))


### Bug Fixes

* **daemon:** configs found in a home that is a link or named as a skipped directory ([2042ea1](https://github.com/xseman/pando/commit/2042ea17061c586d14ffd4c20b36663156935025))
* **daemon:** no note for a busy usage service ([abf68e1](https://github.com/xseman/pando/commit/abf68e13ab0d3294ebc7ad7cfd7b725de532c8be))
* **ui:** Usage limits back under their account's name ([37ec399](https://github.com/xseman/pando/commit/37ec399c7a4b5fd7748f5ccdcd526da8803b1eb6))

## [0.11.0](https://github.com/xseman/pando/compare/v0.10.0...v0.11.0) (2026-11-11)


### Features

* **daemon:** plan limits by sign-in and profile switching ([c07417a](https://github.com/xseman/pando/commit/c07417a214f0a54dfc910e43323db483078a06fb))
* **git:** choose the agent and style that write commit messages ([daa5c43](https://github.com/xseman/pando/commit/daa5c43381380753804396caa65631a384b6aab4))
* **ui:** a session names the profile it runs in ([9d43ae3](https://github.com/xseman/pando/commit/9d43ae332b7316ec1f29ea2b55ce14ec67ecaca8))
* **ui:** a tip naming the model behind a Usage meter's mark ([250db86](https://github.com/xseman/pando/commit/250db86bdcfb3fb1bb67b5ae0699aae99b3e4e8b))
* **ui:** a tip on an account's use in Usage ([1d44380](https://github.com/xseman/pando/commit/1d44380bff7d3a3d1395be28113d38aefe0c57bb))
* **ui:** Add Project first in Open Project ([e82c2d6](https://github.com/xseman/pando/commit/e82c2d684ff77b1f7d56fca0c06f42782127e19c))
* **ui:** header tabs light under the mouse ([194ead5](https://github.com/xseman/pando/commit/194ead53425aad9f095fd26dad32b864262fc974))
* **ui:** home, end, pgup and pgdown in pickers ([a9d1a04](https://github.com/xseman/pando/commit/a9d1a041d56ccd0742d368488a0364c31a2b4f9f))
* **ui:** open pickers and dialogs in the middle over a dimmed frame ([b305973](https://github.com/xseman/pando/commit/b305973fcaffc39939022509035531d0f0f5f4ad))
* **ui:** opening a row found in Sessions clears its filter ([c967d66](https://github.com/xseman/pando/commit/c967d6632ba735be12f8a709f857fc09f662bcf5))
* **ui:** pinned sessions show their branch ([1bcc7cf](https://github.com/xseman/pando/commit/1bcc7cf961b7fe0294e7751ea3daf32dc5c2407b))
* **ui:** quick open lists changed files, lines by file and commands ([01e1289](https://github.com/xseman/pando/commit/01e1289ce5e29bdde46f27e86f36cbd82fad6da1))
* **ui:** saved prompts on alt+i ([6b6ac0d](https://github.com/xseman/pando/commit/6b6ac0d0306943f32e890ab4216ce732114ea128))
* **ui:** Usage is the tab after Sessions ([8e25e23](https://github.com/xseman/pando/commit/8e25e2311d4dcd9c02e07a422fd1a0f3169d1461))
* **ui:** Usage tab with plan limits and Move to Profile ([a37efd2](https://github.com/xseman/pando/commit/a37efd2f0ccbe83b3e420902ca7b519ad2645961))


### Bug Fixes

* **claude:** run in the foreground where --bg finds the workspace untrusted ([7de4c9e](https://github.com/xseman/pando/commit/7de4c9e3cc9e0fdd44cb41bd8cd744ac79340aa5))
* **daemon:** a cancelled resume picker closes its session ([1ea4dfe](https://github.com/xseman/pando/commit/1ea4dfe92e19fff763115f17a4979a6a144e8ad0))
* **daemon:** an agent suspended with ctrl+z comes back ([d67b78d](https://github.com/xseman/pando/commit/d67b78d603ec33a119f79dff4cf401039f6bb752))
* **daemon:** no unknown key warning for the left and right columns ([b54347c](https://github.com/xseman/pando/commit/b54347c9c60a40aa597e2841cac8e9c5c805a177))
* **daemon:** tell subscribers an asleep session moved profile ([bc440f3](https://github.com/xseman/pando/commit/bc440f38ca8e33c03a593cd03943c26af8edd03c))
* **ui:** an empty file opens ready to edit ([ae5279d](https://github.com/xseman/pando/commit/ae5279d358499453ed5ca0c5a890ca4b03716133))
* **ui:** quick open keeps its tabs whole when Text's count does not fit ([894caa8](https://github.com/xseman/pando/commit/894caa87a046ae1a2be0dc425249de6bf5270eae))
* **ui:** quick open's All finds a project with no session ([6a9b21d](https://github.com/xseman/pando/commit/6a9b21dc88ea7b8d682130af96c015b923ba304c))


### Performance Improvements

* **ui:** draw modals and quick open several times faster ([f79ad16](https://github.com/xseman/pando/commit/f79ad1619939ec4756467b627b2ab5618a71a0d2))


### Documentation

* **demo:** re-record every GIF and the hero ([f32c3b6](https://github.com/xseman/pando/commit/f32c3b63c58d4bac355c956e177442b71329e2bd))
* **demo:** Usage and quick open GIFs, the merge through Merge Branch… ([a5d0ba2](https://github.com/xseman/pando/commit/a5d0ba239ede68b7fd701521774bacd7f847346f))
* **readme:** quick start after install, development and license ([271964d](https://github.com/xseman/pando/commit/271964de3174ebb7bdc58c432b5a714659cddd07))
* rename CLAUDE.md to AGENTS.md ([983c802](https://github.com/xseman/pando/commit/983c8022acd8989e631741ccabb940a3f3a3437d))
* what moving a session to another profile asks and costs ([e47c522](https://github.com/xseman/pando/commit/e47c522d75323d28289438ae3fbc339bf0bd56d8))


### Maintenance

* **proto:** ConfigDir moves from daemon to proto ([6458489](https://github.com/xseman/pando/commit/6458489aa74465434aa80ac83c331810d770aad2))

## [0.10.0](https://github.com/xseman/pando/compare/v0.9.0...v0.10.0) (2026-11-06)


### Features

* **ui:** ↓ from the folder picker's path lands on the first folder, past .. ([a5ea2e2](https://github.com/xseman/pando/commit/a5ea2e2ace4784c8f6d88001ef0a5c8edb30264d))
* **ui:** ⏎ on the folder picker's path goes into the folder it names ([e9ae381](https://github.com/xseman/pando/commit/e9ae38117d2577df9f0977eb3d33034ed00d58b6))
* **ui:** a binary file's card opens it in the default app ([71fb238](https://github.com/xseman/pando/commit/71fb2384033bdb1b45c4209d1c3a39ee08b3b112))
* **ui:** a quiet tail under the Sessions tree ([abeafad](https://github.com/xseman/pando/commit/abeafad55124db16926c391db26dfdf0c835f9cb))
* **ui:** a session going to work opens its folded project ([2cae493](https://github.com/xseman/pando/commit/2cae49386c23f9fd7549475ff00be721fa986924))
* **ui:** Abort Merge while a merge is in progress ([3c6393e](https://github.com/xseman/pando/commit/3c6393ebe1af087fd4e31b649e8954fcff495528))
* **ui:** Checkout to… and VS Code's branch commands in the palette ([52d4de2](https://github.com/xseman/pando/commit/52d4de2696de965afb68b0f14afa12ad8e386bcc))
* **ui:** each worktree keeps its panel's tab ([c80fab5](https://github.com/xseman/pando/commit/c80fab5f8b5ed021b61af43371d12c08efc3024a))
* **ui:** folder picker completes the path on tab, ↑ back to it, ← → across columns ([a5bf087](https://github.com/xseman/pando/commit/a5bf087d19eed6e4e2fbbeb9cf5cf20e375d317d))
* **ui:** Merge Branch…, as VS Code's Merge… ([479ccd8](https://github.com/xseman/pando/commit/479ccd89d8805f9f14f9e7d3cce8b4fe30f01e87))
* **ui:** Other Projects lists the three used last first ([a5222e8](https://github.com/xseman/pando/commit/a5222e8a922ea784747f7661a8661172c4dd15f9))
* **ui:** pinned sessions grouped under their project ([244856c](https://github.com/xseman/pando/commit/244856c29a95b5536dd9d48eb54ece89833f0751))
* **ui:** quick open's All, Files, Sessions and Text tabs ([d0ec511](https://github.com/xseman/pando/commit/d0ec511adf56ddcc85fe67da6ba8564a5a385768))
* **ui:** quick open's Sessions tab is the Sessions tree ([38dd3e6](https://github.com/xseman/pando/commit/38dd3e65a00076a46b7643c1fefb600f6c12c4dd))
* **ui:** Rename Branch… and Delete Branch…, as VS Code's ([38d755d](https://github.com/xseman/pando/commit/38d755dbb3f83dec69d00e391514c8fb65147f07))
* **ui:** Sessions lists what is awake on top, the rest A–Z ([e430347](https://github.com/xseman/pando/commit/e43034715b6bdc6cbe6cf5e1fd555910743f4c57))
* **ui:** Sessions pins a whole project under Pinned ([3bfd5c6](https://github.com/xseman/pando/commit/3bfd5c64e718ab2084b4a5c7e4b4b48ac952b8d7))
* **ui:** Sessions' filter finds words, without accents, by folder ([16c321d](https://github.com/xseman/pando/commit/16c321dfbf3c7e78c5204af5af12e3b9e8b94cd6))
* **ui:** the three projects used last under their own Recent caption ([07f4c1d](https://github.com/xseman/pando/commit/07f4c1dcd35ce687fa3ed1adedb44ba08d953df2))


### Bug Fixes

* **daemon:** a claude scrolled back to the bottom no longer stays running ([72e5edf](https://github.com/xseman/pando/commit/72e5edf5348a82dc4f7a377fda0f481df362d8e6))
* **daemon:** a session killed right after it started stays killed ([a1e0adf](https://github.com/xseman/pando/commit/a1e0adfca3073d2bd8e02bbd6ebd944d097e496a))
* **daemon:** claude's quoted phrases no longer set a session's status ([711dffa](https://github.com/xseman/pando/commit/711dffa2bee790aabf9e7809f81be351a1885b89))
* **daemon:** kill and stop no longer hang on a job holding the terminal ([af99d8e](https://github.com/xseman/pando/commit/af99d8e7a55cac8b1fb0b092530fd63eb4ad3aae))
* **daemon:** session.wait ends with its caller and with its session ([7ea03bd](https://github.com/xseman/pando/commit/7ea03bdcf6c0957c15150cb4b3a73e6d063f8f83))
* **daemon:** shell only while a command alone keeps a session running ([c0f413c](https://github.com/xseman/pando/commit/c0f413c97a38785cd23c6836bf917f93f460983a))
* **daemon:** the detached-job kill test builds on Windows ([55f5d17](https://github.com/xseman/pando/commit/55f5d17a70acb1aac1b7d04754da204026293dbc))
* **git:** git speaks English in any locale ([7f99c9f](https://github.com/xseman/pando/commit/7f99c9f64a5467c1835d46b421791e60654f0d1e))
* **ui:** a closed language server's late reports are dropped ([48de916](https://github.com/xseman/pando/commit/48de916787a799985705bf20107f60877f0dd76d))
* **ui:** a folded project with no session goes on top when switched into ([86ae9f3](https://github.com/xseman/pando/commit/86ae9f3569440cf548e53682d15ac2d06acb32e2))
* **ui:** a paste into a picker runs its change as typing does ([363db52](https://github.com/xseman/pando/commit/363db52dd0c8b4881f2b154fdfd726141ea57b54))
* **ui:** a picked project stays on top until its pick expires ([6931c2c](https://github.com/xseman/pando/commit/6931c2cfbfbdba62aac7224db416947b41752a92))
* **ui:** a picker row cut short keeps a blank before its hint ([9c0aea7](https://github.com/xseman/pando/commit/9c0aea762cf48ef866da03ad111bff79abf48054))
* **ui:** a project picked on top draws as active ([eb6c255](https://github.com/xseman/pando/commit/eb6c255cb576d41c782eda6ac3f5e88e981f110e))
* **ui:** a project whose last session closes stays on top ([ae2a3e8](https://github.com/xseman/pando/commit/ae2a3e87bea72ee8bf0b191bbde48511b969e5bb))
* **ui:** a switch into Recent or Other Projects shuts that caption ([f52d927](https://github.com/xseman/pando/commit/f52d927970c8d87927d40d574bbee66ec51df316))
* **ui:** focusing the empty main area keeps the welcome text in place ([38b9def](https://github.com/xseman/pando/commit/38b9def088985d553f1c33714ee84f5f86ef4ebd))
* **ui:** Go Back brings no discarded edits back and keeps no clean files ([94c6db3](https://github.com/xseman/pando/commit/94c6db38efdcd017c61db319bccf44c78d91e4f4))
* **ui:** keep pinned projects on top of the Sessions tree ([f06827a](https://github.com/xseman/pando/commit/f06827a0a1e22ce05748c5be105da50e466e3155))
* **ui:** no blank row between folded Recent and Other Projects ([7984c10](https://github.com/xseman/pando/commit/7984c107dd89db7514286059d648f7c84ac28958))
* **ui:** no zombie left per sound, opened link or crashed server ([ce7b245](https://github.com/xseman/pando/commit/ce7b245e4e58907ca756654b1580ce480ed0d12a))


### Performance Improvements

* **daemon:** an asleep session keeps a screen for its notice alone ([6e8e6ee](https://github.com/xseman/pando/commit/6e8e6ee7df9ff3381ba7d7e980f9e71f5454fd6c))
* **daemon:** scrollback rendered from the screen, parser buffer 64 KiB ([554a7a1](https://github.com/xseman/pando/commit/554a7a18f598d67de89280038af937996b805a87))
* **ui:** editor tabs laid out once a frame, no copy of every editor ([c5dbf73](https://github.com/xseman/pando/commit/c5dbf73d8ba9ddb7bc6211d97762c8f761591be3))
* **ui:** git refreshes back off while idle, files read on a change ([3c46d9b](https://github.com/xseman/pando/commit/3c46d9b22576422355a4c51e706082756c0c2caa))
* **ui:** Source Control drawers reload on a git change, not every tick ([25cd31f](https://github.com/xseman/pando/commit/25cd31f82353bd9ca1f39cafc9a3735376d8704b))


### Documentation

* **views:** describe pinned sessions under their project ([1ed0ae9](https://github.com/xseman/pando/commit/1ed0ae9d6b452bfda1cadcbdfd0a93c4992ee068))
* **views:** wrap the Other Projects paragraph ([1ebc1ab](https://github.com/xseman/pando/commit/1ebc1ab132ffc218b9818302ccecebe3c79303a1))


### Build System

* **deps:** ultraviolet and vt from forks until upstream takes them ([7ececfd](https://github.com/xseman/pando/commit/7ececfd56165d2c415a2603445f849cb8e398b2f))


### Maintenance

* **ui:** Search's background run and a match's column, for reuse ([e366ee0](https://github.com/xseman/pando/commit/e366ee0ba66029153329b4bb631302905bebb436))
* **ui:** Sessions builds a project's rows in one place ([4b1147a](https://github.com/xseman/pando/commit/4b1147aacf70f4bfd5ce711f1677586fc55aff45))


### Testing

* **ui:** the status bar's project switch shuts No Sessions it came from ([65569e8](https://github.com/xseman/pando/commit/65569e8be3d151fdb80ff7afb2b5079f98a1aeeb))

## [0.9.0](https://github.com/xseman/pando/compare/v0.8.0...v0.9.0) (2026-11-01)


### Features

* **cli:** session send and keys wake an asleep session ([bc51e1b](https://github.com/xseman/pando/commit/bc51e1b449cd2fef80c995865d514b79d1e303b3))
* **daemon:** a worktree's shells move among each other, whatever their parent ([0844ecc](https://github.com/xseman/pando/commit/0844eccd66af668b6d69aa7ff60446ecb8a9ff49))
* **daemon:** sessions sleep after an hour by default ([c16104b](https://github.com/xseman/pando/commit/c16104b5bf49aa400325524c3b08d61b30d10632))
* **ui:** a + after the editor tabs opens a file or a session ([dfcb69f](https://github.com/xseman/pando/commit/dfcb69ff3f8fc4ae22ba63beed503f39f32127a1))
* **ui:** a click on any Spaces project's name switches to it ([5cbeccc](https://github.com/xseman/pando/commit/5cbeccc21926eb4a3fbab28641dbf2208c16b5e2))
* **ui:** a Customizations tab beside Sessions ([3c38b76](https://github.com/xseman/pando/commit/3c38b76af727dff5159acbd73c7e4d842483c7ac))
* **ui:** a double click past the tabs shows the welcome screen ([38cc6ac](https://github.com/xseman/pando/commit/38cc6acfb62a35afaadb232ac359be94b73d1007))
* **ui:** a Spaces project's chevron under the pointer is raised as a button ([43a58f1](https://github.com/xseman/pando/commit/43a58f1cc85644701cea3f3613ba90dd8c980979))
* **ui:** a tab held at the bottom's middle opens a row under all groups ([d0af04d](https://github.com/xseman/pando/commit/d0af04df7ca27a6d358b738b1c3704c462eff838))
* **ui:** a worktree's sessions share its Terminal panel's shells ([92c6216](https://github.com/xseman/pando/commit/92c6216c00ad7d90076991af3510e1c0cdf96c0d))
* **ui:** alt+a goes to the next session waiting on you ([3eab59f](https://github.com/xseman/pando/commit/3eab59f9760e8901cec7a000221ac9a456384182))
* **ui:** alt+n opens the + beside the tabs, and the palette has it ([16c60d7](https://github.com/xseman/pando/commit/16c60d7920d124ddf1e3c3f33ac9904041389a62))
* **ui:** ctrl+shift+d deletes the line in the editor ([484ff9f](https://github.com/xseman/pando/commit/484ff9f799a30b629811ae543d6dccd7a4a01bed))
* **ui:** Resume Session in the + menu ([7f4bdd2](https://github.com/xseman/pando/commit/7f4bdd251d63dc2aff60ecc126b859cb4fef1fb1))
* **ui:** Spaces is called Sessions ([90fb580](https://github.com/xseman/pando/commit/90fb580205a353feecb7d26b182dc9551cfbd4a7))
* **ui:** the drawers sit under a TOOLS strip, as NO SESSIONS in Spaces ([73cc994](https://github.com/xseman/pando/commit/73cc9946c8a33ce20170997f6478b54d7972bc52))
* **ui:** the empty area has the +, alt+s starts a session anywhere ([5f38a7f](https://github.com/xseman/pando/commit/5f38a7f65a87a4fd4b0092df863bb8fb36f25c8a))
* **ui:** the focused group's content is framed on every side ([f858819](https://github.com/xseman/pando/commit/f8588190c10b542c862a4979bf5be2afb7758d4f))
* **ui:** the focused group's frame is drawn heavy ([7d6c151](https://github.com/xseman/pando/commit/7d6c1516ebc80ef951cc7efa3b81bd4330e45918))
* **ui:** the panel is framed apart and moves into the sidebars ([c36992d](https://github.com/xseman/pando/commit/c36992d90443c61136e8387328d3070796f1a067))
* **ui:** the sidebar strips read in title case ([7aca2a9](https://github.com/xseman/pando/commit/7aca2a9cc7f4ea33b4a017090d561e436d0c9eb0))
* **ui:** tree chevrons are VS Code's codicon twisties with Nerd Font icons ([d1930b9](https://github.com/xseman/pando/commit/d1930b9ee7d1e64ae2d35f1d64cbc0c567e5bd44))


### Bug Fixes

* **daemon:** asleep sessions keep their name ([f973339](https://github.com/xseman/pando/commit/f973339b9f708ac7aab00fe1aec7aab2a8ff3a09))
* **daemon:** only an agent sleeps on its own ([482cb93](https://github.com/xseman/pando/commit/482cb9396799de44ab29bb589b94b25f1224690a))
* **daemon:** Updated moves on real work, not on a redraw's flip ([4eb1a40](https://github.com/xseman/pando/commit/4eb1a402539a6940a52858b9b09160263039e257))
* **lsp:** inserts at one position keep the server's order ([4dc3d21](https://github.com/xseman/pando/commit/4dc3d21b845cfb5d63bbde99193d9582a4c91cd9))
* **ui:** a long session name no longer drops its tab off the strip ([690df0d](https://github.com/xseman/pando/commit/690df0dceeee15686f7e8a7b9ad00c0a7b81f5a0))
* **ui:** a selected folded header with whitespace marks keeps its ⋯ ([c11e09d](https://github.com/xseman/pando/commit/c11e09d78c3a5768a4a32da5a3aa0e9a4a29aae0))
* **ui:** a session dropped on a session joins its strip ([8278c1e](https://github.com/xseman/pando/commit/8278c1e60a6973c6dc3d1b78cdef169c8a94aaee))
* **ui:** a session in a group without the keyboard keeps drawing ([783f524](https://github.com/xseman/pando/commit/783f5247ad8b5a0cb730eb0a5e6262de7aedfe91))
* **ui:** a terminal's screen no longer fetches the other terminals ([dfa6354](https://github.com/xseman/pando/commit/dfa6354d3fb7d27642c3b50b27af76b95455d237))
* **ui:** an esc with a mouse report behind it stays an esc under tmux ([df69687](https://github.com/xseman/pando/commit/df69687a457e831a3310290cf07cac7274875f55))
* **ui:** dimmed text is a color, not SGR faint ([7f87f8f](https://github.com/xseman/pando/commit/7f87f8f19a936395649b4360c43ea8c083d588ab))
* **ui:** key hints say alt+, not M- ([c3467c1](https://github.com/xseman/pando/commit/c3467c1f75454080ecdd304558973c15ed0083f2))
* **ui:** output no longer resizes a session between two TUIs ([867981d](https://github.com/xseman/pando/commit/867981dd08435a53a8a00792c6ec5ce68e20e9fc))


### Performance Improvements

* **ui:** a file's indent guides are counted once per text ([702e85a](https://github.com/xseman/pando/commit/702e85ae3498c1e25a5d82a58bf5e8899e1a7a99))
* **ui:** a frame takes what the last frame drew ([0abc389](https://github.com/xseman/pando/commit/0abc389ecf38997de8f243c629bd01684864e755))
* **ui:** a gutter's line number styles are built once per color pair ([86efe6b](https://github.com/xseman/pando/commit/86efe6b57adde46a94856082045ef1a15c66414e))
* **ui:** a modal measures its items once, not on every frame ([0f10cd0](https://github.com/xseman/pando/commit/0f10cd0eabbb88d569d234250f9d915e4e90c7d6))
* **ui:** a screen event fetches only the terminals of its session ([864971f](https://github.com/xseman/pando/commit/864971f26d1860b5dc56c77fc3d7e2c09f4c3969))
* **ui:** keys typed into a modal draw it over the frame drawn once ([f22b788](https://github.com/xseman/pando/commit/f22b7889a2411cac29f26e440bb6958fc31e64ad))


### Documentation

* **demo:** hero shows two sessions at work ([846528f](https://github.com/xseman/pando/commit/846528f5d63183f243ecc766ab955fbed4d29ecf))
* **demo:** re-record every GIF with panel borders ([6c0e20f](https://github.com/xseman/pando/commit/6c0e20f762ca722ca140ec37b2c4d04e65aa1457))
* **demo:** re-record the GIFs after a frame by frame review ([6f6e709](https://github.com/xseman/pando/commit/6f6e70984b295df613016d3f0be625827d3b203c))
* **demo:** record the tapes with panel borders ([8ffbc36](https://github.com/xseman/pando/commit/8ffbc36faeb3f4c341a578ba04186892fd537729))
* **keys:** alt+n's row names the resumed session too ([2cc3db8](https://github.com/xseman/pando/commit/2cc3db817331cd799047f5e805092f500c32762a))


### Build System

* **deps:** bubbletea v2.1.1, its renderer's flush about a quarter faster ([99a4039](https://github.com/xseman/pando/commit/99a40398fc030464d235dba085cdec946e609d02))


### Maintenance

* **ui:** pickers of sessions build their rows in sessionItems ([4d314c2](https://github.com/xseman/pando/commit/4d314c20a83ee961333778df0f6093501d0504ea))


### Testing

* **daemon:** the sleep goroutine reads no session the loop rewrites ([6e9be0a](https://github.com/xseman/pando/commit/6e9be0a9fb8ab396b4e9111cf45302e8f660ec26))
* **daemon:** torn sessions file without a race ([e56f507](https://github.com/xseman/pando/commit/e56f507d8bde08919f9d02127b4aa813e79bc9dd))

## [0.8.0](https://github.com/xseman/pando/compare/v0.7.0...v0.8.0) (2026-10-29)


### Features

* **daemon:** a first config picks nerd icons when a Nerd Font is installed ([1f9c17e](https://github.com/xseman/pando/commit/1f9c17e8070e41ee3096bd52ed2243c7b87c13ca))
* **font:** install Symbols Nerd Font Mono from the nerd-fonts release ([6618195](https://github.com/xseman/pando/commit/66181959b321f0d3ee5dcaa47cd8f9bc7a542b8f))
* **ui:** a file or a session dragged out carries its tab under the pointer ([505093e](https://github.com/xseman/pando/commit/505093ec4ff474ce1c2a3ac7bbb8a7e027614b70))
* **ui:** a folded Spaces project counts its sessions ([efa1b62](https://github.com/xseman/pando/commit/efa1b623e97ead676f32e062bde3581c719f50e0))
* **ui:** a Spaces project folds on its chevron only, its name switches to it ([6e911e5](https://github.com/xseman/pando/commit/6e911e5613e968b33d72b1c6f281db6e6b8d4b32))
* **ui:** a title starting with the session name's issue key replaces the name ([f0f3b28](https://github.com/xseman/pando/commit/f0f3b288ca57b157253e9c228ce19dd28993e1de))
* **ui:** drag an Explorer file or a Spaces session into editor groups ([e7ef84b](https://github.com/xseman/pando/commit/e7ef84b900ec777f0a495e7b5b40e94b48510ded))
* **ui:** session tabs move among the files' tabs ([2e88b39](https://github.com/xseman/pando/commit/2e88b39f12c4e498e7c47a4c4fa822edbe99c581))
* **ui:** the harness picker lists the newest sessions' harnesses first ([819b398](https://github.com/xseman/pando/commit/819b398a63453bd0443a38625a244547591620b6))
* **ui:** the status bar offers a Nerd Font when none is installed ([c5f04f2](https://github.com/xseman/pando/commit/c5f04f24bc4b0f7f2f50166980f7c3628add8973))


### Bug Fixes

* **daemon:** an agent's screen says blocked where /proc is missing ([a5e5227](https://github.com/xseman/pando/commit/a5e52279614de544203f5f4f01fca923f8b52978))
* **ui:** a lit group divider no longer panics on an empty frame list ([eb93b32](https://github.com/xseman/pando/commit/eb93b326c56a8c2e619a4f973d642deef60084ce))


### Performance Improvements

* **ui:** a drag draws only its overlays over a frame drawn once ([4be9186](https://github.com/xseman/pando/commit/4be9186ace96a36b4ccc8b9b14e00f3c734cc4bc))
* **ui:** mouse motion draws a frame per 1/60 s, not per motion ([ffa44e9](https://github.com/xseman/pando/commit/ffa44e955b4b110510e89b7650295c55eeb2a4be))
* **ui:** wcSafe line by line, a line the last frame had reused ([fbdd830](https://github.com/xseman/pando/commit/fbdd8309e3099efa82d29b6dfc465d2234f0b8e8))


### Testing

* **font:** the offer test installs into the platform's own font directory ([052e646](https://github.com/xseman/pando/commit/052e6466ecda0645247e9c7e3a880e7591f7e355))

## [0.7.0](https://github.com/xseman/pando/compare/v0.6.0...v0.7.0) (2026-10-28)


### Features

* **config:** Spaces docks on the right by default ([b357326](https://github.com/xseman/pando/commit/b357326b86e966a3bfcba70ee452fe950ada3c54))
* **daemon:** list codex, agy and grok subagents too ([d91649c](https://github.com/xseman/pando/commit/d91649c2d2681a22466c3288f9b6bc5e53570b2f))
* list a claude session's running subagents in Spaces ([9260c9d](https://github.com/xseman/pando/commit/9260c9d626b818b81b313653dc3f5b0cc7b4c0f5))
* **ui:** a double click on a divider evens the two groups beside it ([36744e7](https://github.com/xseman/pando/commit/36744e7040feef1edce4f6e43279573003da7d5d))
* **ui:** a group added or closed shares the room evenly ([87acc79](https://github.com/xseman/pando/commit/87acc7926f8b89df859f512aa5a589382d1af4f7))
* **ui:** a linked worktree's ✕ in Spaces on hover deletes it ([b227a87](https://github.com/xseman/pando/commit/b227a870ec216de50698731ca0ec7e6b5ccf323b))
* **ui:** a rule over No Sessions folded too ([5bc05fc](https://github.com/xseman/pando/commit/5bc05fc2a4a247ec262ceeb515ac3c8b18769a44))
* **ui:** a search button in Spaces' header ([6b5c8fd](https://github.com/xseman/pando/commit/6b5c8fd0ac1e4e1bd03ba5349bd46ac48c1e9bb9))
* **ui:** a session's ✕ in Spaces on hover kills it ([c1fc850](https://github.com/xseman/pando/commit/c1fc850d98283a7d2874eda0bc5b9906d1e04a0e))
* **ui:** carry a dragged tab under the pointer, as VS Code does ([2c263d7](https://github.com/xseman/pando/commit/2c263d77e2078ed3d7b74fc02034898e3901f51a))
* **ui:** collapse or fold the Source Control drawers at once ([2ce0cb8](https://github.com/xseman/pando/commit/2ce0cb8ddc74adff41913eac66f2644a48da51a1))
* **ui:** compare HEAD with a picked branch, tag or typed revision ([e1d4d26](https://github.com/xseman/pando/commit/e1d4d26886abe50354bb0793168e39b924c8c863))
* **ui:** ctrl+p and ctrl+shift+p reach their palettes from anywhere ([1c0d1b5](https://github.com/xseman/pando/commit/1c0d1b5a8f8577f16102808fc7f2ea60435bd7ff))
* **ui:** ctrl+w or ctrl+d closes a split's group showing nothing ([2ae6a0a](https://github.com/xseman/pando/commit/2ae6a0ac199120de567c6d37e2ee56e5fd9be3ba))
* **ui:** discard a folder's changes in Source Control ([da68dd5](https://github.com/xseman/pando/commit/da68dd5297aad80c36ea03966f724b4f3175946d))
* **ui:** editor groups in place of the docked session column ([bf85723](https://github.com/xseman/pando/commit/bf8572300c34fcfe1181f42a5ed89b3b7a517456))
* **ui:** frame the focused group, pulse one whose session needs you ([c82a617](https://github.com/xseman/pando/commit/c82a61750825300d7b0d583d6143527685ba79e5))
* **ui:** light a diff's hidden-lines row under the mouse ([4603941](https://github.com/xseman/pando/commit/460394142de08e67a6333fcb44fce1252f564dca))
* **ui:** n on the welcome screen starts a session ([74146ef](https://github.com/xseman/pando/commit/74146ef9e1478ade770bfe91e5eb83d5c6583646))
* **ui:** No Sessions lists its projects a dimmed row each ([4186e1b](https://github.com/xseman/pando/commit/4186e1b8745fb56c73c5b9862ed7a5849343b40d))
* **ui:** session tabs in their Spaces glyph color ([4fd03de](https://github.com/xseman/pando/commit/4fd03de7f362364d539f963874627ec33b636736))
* **ui:** show a tab's close button while the mouse is on it ([ec7dba8](https://github.com/xseman/pando/commit/ec7dba8bdef267fb28b604fdfe5bb6c21aaf6543))
* **ui:** Spaces holds a lone checkout on its heading, groups by state ([db9cdc2](https://github.com/xseman/pando/commit/db9cdc23e2b88784187e8bd5fed49f3ae5500403))
* **ui:** Split Sessions in Spaces opens a worktree's sessions side by side ([59fe12e](https://github.com/xseman/pando/commit/59fe12ee7d674b530cfd70bc061ffec47e475a6b))
* **ui:** tint session tabs apart from file tabs ([d63e08b](https://github.com/xseman/pando/commit/d63e08baacb62717f2f687647cc2a8c54ae91e10))
* **ui:** toggle comments in every language chroma colours ([501a7e5](https://github.com/xseman/pando/commit/501a7e5aee9ab60b4bcdf1b0df6b7822ace9f4c8))
* **ui:** w, a and 3 on the welcome screen do what its text says ([351d9f6](https://github.com/xseman/pando/commit/351d9f696fc63ca27a92f51b41b1318f6ca635fa))


### Bug Fixes

* **daemon:** a redraw under claude's idle prompt is not running ([21c313e](https://github.com/xseman/pando/commit/21c313ec2288c95f42adfb8d8840c38b5e816600))
* **daemon:** a restart keeps a session's Updated ([eab0e3e](https://github.com/xseman/pando/commit/eab0e3eb27bab0fccf60c5356b5f55446b13d505))
* **proto:** start the daemon in a systemd scope of its own ([eecc07d](https://github.com/xseman/pando/commit/eecc07d1ede88d638e085dcb010160272e1fa743))
* **ui:** a click on the session on screen keeps its tab ([0474ebc](https://github.com/xseman/pando/commit/0474ebc38c6560a0755283fb5f529e12d6468acd))
* **ui:** a darker green for ok in the light theme ([0d08c4e](https://github.com/xseman/pando/commit/0d08c4e963318873c3746f44beabd81e9eb1c56a))
* **ui:** a session shown without a tab keeps one when another opens ([1ebd5d2](https://github.com/xseman/pando/commit/1ebd5d248ab53a9cdb8db846428540559e1bc030))
* **ui:** ctrl+/ comments a whole selection and takes it back ([18626c7](https://github.com/xseman/pando/commit/18626c7e7c5e21d1b3b5f1a80855c5bb316b50ec))
* **ui:** keep the folder picker's path readable without focus ([49b3c12](https://github.com/xseman/pando/commit/49b3c12747eb8e19bf2c8f0986f4fde4cbbfbdd5))
* **ui:** offer no split for a group's only tab dragged over its own group ([b5a0fe4](https://github.com/xseman/pando/commit/b5a0fe472da7aac7ac947159718737a23d9f9b57))
* **ui:** put the status bar's border right on the bar ([da66fd8](https://github.com/xseman/pando/commit/da66fd8a10c0e86129331bded80916591dc3f070))


### Documentation

* bring the docs in line with the last week's changes ([2fecdfe](https://github.com/xseman/pando/commit/2fecdfed7681407b424ea64adbd3b419f2971119))
* **demo:** a hero still with Spaces on the right, tui.gif in the tour ([2367e5f](https://github.com/xseman/pando/commit/2367e5fb2d344e70291e130cace3d96ce8e43237))
* **demo:** hero with a file and a session side by side, groups.gif ([66c44ce](https://github.com/xseman/pando/commit/66c44ce23ac54783c5692a1b2777e141bfe3420b))
* **demo:** hero with the activity bar ([8be7869](https://github.com/xseman/pando/commit/8be786939ba018b1afd7f2583e7ed30db8980e68))
* **demo:** re-record every GIF and the hero ([76013bc](https://github.com/xseman/pando/commit/76013bca94a3f7c9065654c9c2c4d98ad3884502))
* editor groups replace the session column ([a4af052](https://github.com/xseman/pando/commit/a4af052006df2e92a9c7ec98364efdab3daa2aee))
* **skill:** name sessions after the house style, branch or task ([27dcee9](https://github.com/xseman/pando/commit/27dcee9105efd11ec168b2aad7e840e0c4178391))


### Testing

* **e2e:** pin the right sidebar empty, Spaces starts there now ([fe65877](https://github.com/xseman/pando/commit/fe658773e3af7e644a85895514a76bc07ac23e70))
* **windows:** give PowerShell 45s to start on a slow runner ([bf13824](https://github.com/xseman/pando/commit/bf13824780eb106ae1371f3413216bf6be46db57))

## [0.6.0](https://github.com/xseman/pando/compare/v0.5.0...v0.6.0) (2026-10-20)


### Features

* **config:** put the activity bar down the sidebar edge by default ([8e4ea57](https://github.com/xseman/pando/commit/8e4ea572b75191632f19ae9322eb44a46699ec4f))
* **daemon:** keep named databases in config.toml's [databases] ([6db19f0](https://github.com/xseman/pando/commit/6db19f0e44859bbaebaf7d9633c1b9d4781524c9))
* **daemon:** keep pinned Spaces sessions in state.json ([38f2fdb](https://github.com/xseman/pando/commit/38f2fdb0a4463c73c950d32b5e4852cac8c90f57))
* **daemon:** put sessions to sleep and wake them ([924d119](https://github.com/xseman/pando/commit/924d1196c942b5562d2798be071b4d30b08188be))
* **daemon:** tell a screen's width and the directory in front ([bbe71e6](https://github.com/xseman/pando/commit/bbe71e63e7671131f82cf99a8414b07180e58aca))
* **db:** read and edit SQLite, Postgres and MariaDB through their clients ([f6b0fd8](https://github.com/xseman/pando/commit/f6b0fd84d3a28d66e58a9e5f939844d947f2f8ff))
* **git:** blame one line of the editor's text ([f6cabb6](https://github.com/xseman/pando/commit/f6cabb62d5395db7fbf39e56ea41fcd599c6592c))
* **git:** list files by name pattern, ignored ones too ([ecb6f44](https://github.com/xseman/pando/commit/ecb6f4438ea20793eb36d32fe5b600445abcde0e))
* keep a scrolled-back session page on its text ([db3ff64](https://github.com/xseman/pando/commit/db3ff6499fe9e3fc45ebb886f78aa7e0c7ba3fdc))
* **lsp:** ask for hover, signature help and formatting ([5d41bd0](https://github.com/xseman/pando/commit/5d41bd0d4a1a177b8e2f59a8238a26c77aa2c869))
* open FILE:LINE:COL from the command line ([6312f31](https://github.com/xseman/pando/commit/6312f31efa9761c09c1f115d20bc5d89bd79eab4))
* refuse a nested TUI inside a pando session ([e52b3c1](https://github.com/xseman/pando/commit/e52b3c1e37bb1791848db72bd8cd4686ba836425))
* run separate pando instances with --instance ([292eeb6](https://github.com/xseman/pando/commit/292eeb66f182f3b2c2f3a8747cd68c0138189b0b))
* show language servers' diagnostics ([7a2cdca](https://github.com/xseman/pando/commit/7a2cdca64b304c2b5ccb8f9e82ddcfd956e290f3))
* **ui:** a bottom panel with Problems and Output; references inline ([855d48b](https://github.com/xseman/pando/commit/855d48b72220493cc0adb0df2b069bd629b3eba2))
* **ui:** a prompt header and streaming results in Search ([89e2c62](https://github.com/xseman/pando/commit/89e2c62306cf93f7b38514fe789ccc3c9288a0ea))
* **ui:** add a Databases view and a table grid ([375047f](https://github.com/xseman/pando/commit/375047fe03c1c6b1ca48c5a2bbe7f6c6eede4d18))
* **ui:** add a tooltips setting to turn the button tips off ([22e71c0](https://github.com/xseman/pando/commit/22e71c0c9ad5ecc7d3f94b9b7eac905e5cf5cdec))
* **ui:** add projects from a folder picker ([efb7503](https://github.com/xseman/pando/commit/efb7503c93242136b5cbc773e2895f1b4343a8ac))
* **ui:** blame the cursor's line in the status bar ([dbc1339](https://github.com/xseman/pando/commit/dbc133908cef0e96b421e9a98d8c3738a4a31ee0))
* **ui:** describe binary files instead of their bytes ([faed33c](https://github.com/xseman/pando/commit/faed33c0cdad695f5b44badfb24c43a396c8329e))
* **ui:** dock a session beside an empty editor ([62ca895](https://github.com/xseman/pando/commit/62ca895c89cc016b074cb5999cc45ac8e5f4d881))
* **ui:** draw a border over the bottom Terminal panel ([cd1f220](https://github.com/xseman/pando/commit/cd1f2206095b3bda281d193f750e7c20dde60abc))
* **ui:** draw a rule over each open Spaces project ([c58f316](https://github.com/xseman/pando/commit/c58f31670b18d7d5e90b59dea00f67e1414e614d))
* **ui:** draw indent guides in every tree ([f748829](https://github.com/xseman/pando/commit/f748829ae78b697daa3a0a694ed97632c142e704))
* **ui:** draw indent guides in the editor ([9bb7152](https://github.com/xseman/pando/commit/9bb715216d80f5ca70a4326ea5a58b79d30cbf7f))
* **ui:** draw indent guides in the Explorer tree ([351f079](https://github.com/xseman/pando/commit/351f0792dcbe622a3ca48f571b8f27183ca26d00))
* **ui:** draw the status bar's rule through the middle of a row ([0432679](https://github.com/xseman/pando/commit/0432679de8655a4cfdd091c849c87d199c93dc61))
* **ui:** drop New Tab in Session and the Spaces tab count ([f0491e4](https://github.com/xseman/pando/commit/f0491e4d55fb69084bb106e57da24cf22485f3e4))
* **ui:** expand a diff's hidden lines in place ([32e9cb4](https://github.com/xseman/pando/commit/32e9cb40490a262943ab5974fbe61fe024049523))
* **ui:** fold code, light the cursor line, finer scrollbars ([c5628d3](https://github.com/xseman/pando/commit/c5628d3e2dc2704e077b21572a3159bc0b434de2))
* **ui:** format with the language server when no tool is set ([d2bd5fd](https://github.com/xseman/pando/commit/d2bd5fdb5e66db858cf4a79813ed1ae14f103b04))
* **ui:** frame Spaces' Pinned as a resizable pane, under its worktrees ([638dff9](https://github.com/xseman/pando/commit/638dff9f7f6aed2d9860990e47594afd29ba7fee))
* **ui:** group context menus, square corners at the pointer ([8e501d2](https://github.com/xseman/pando/commit/8e501d214a543bcd086fceaa18dc6d400a61ec8b))
* **ui:** indent as .editorconfig and the file's own lines say ([58d7592](https://github.com/xseman/pando/commit/58d75920d48afdabaec82ac1480cfd68fe285a84))
* **ui:** keep a worktree's maximized session, file or Terminal across restarts ([2ec4565](https://github.com/xseman/pando/commit/2ec4565cb5d168b9e1fd019f8c7a3f66e3b2590e))
* **ui:** keep each project's GitHub lists and fetch them again when old ([c6210cb](https://github.com/xseman/pando/commit/c6210cbfe5adcfe5e4a58626685ea0823922cb31))
* **ui:** keep each session's own maximized state ([210669d](https://github.com/xseman/pando/commit/210669d66f1990e95adf1051929802f58f5c39e2))
* **ui:** lay a GitHub pull request or issue out as its conversation ([c4978d6](https://github.com/xseman/pando/commit/c4978d66c5c40ec09c23e0526852c61967328a64))
* **ui:** lay the activity bar and status bar out as VS Code's ([3d3e357](https://github.com/xseman/pando/commit/3d3e357a3b127d7de6ee070f0049d2625960e7be))
* **ui:** leave scrolling to a session app that takes the mouse ([440e0b5](https://github.com/xseman/pando/commit/440e0b58f9560cb0bc78e5e48d32fe8d0a2833de))
* **ui:** light status bar items and dialog buttons under the pointer ([d2ae7ca](https://github.com/xseman/pando/commit/d2ae7ca44ac9c5f5648e9408841e6ba47efb2c92))
* **ui:** light the Explorer's active indent guide ([3fdf529](https://github.com/xseman/pando/commit/3fdf529ff461a6ef2bdb3d419d55060f8be25ceb))
* **ui:** Light+ code colors on a light terminal ([f37fe1f](https://github.com/xseman/pando/commit/f37fe1f687a3e21c9be763d6ae8664ab02ebb5a8))
* **ui:** mark a diff's changes on its scrollbar ([9c319b1](https://github.com/xseman/pando/commit/9c319b1aafa33c485b482216b72cb1d02149d56b))
* **ui:** mark a file's changes on its scrollbar ([af14a09](https://github.com/xseman/pando/commit/af14a09443414f6111c70c94fa8e1b5c01db0c64))
* **ui:** mark changed lines in the editor's gutter, VS Code's quick diff ([d74a808](https://github.com/xseman/pando/commit/d74a808e1887238c128fa85d3f8995f95e6a95ef))
* **ui:** mark the session on screen in Spaces, untinted rows ([5de0977](https://github.com/xseman/pando/commit/5de09778883751c03883686ab7e078b00419abde))
* **ui:** mark what a picker's query matched, and say when nothing does ([9b03964](https://github.com/xseman/pando/commit/9b03964213c768703e95fcdb8403254b658d5caf))
* **ui:** name an icon button and its key when the pointer rests on it ([da5e520](https://github.com/xseman/pando/commit/da5e5208eda7c7e59dc67fcf854284d51551059b))
* **ui:** open a terminal's links with ctrl+click ([bb9171e](https://github.com/xseman/pando/commit/bb9171ead97c52467a9b17eb9a129001da7f1d55))
* **ui:** open the GitHub view with only pull requests unfolded ([37e3e87](https://github.com/xseman/pando/commit/37e3e8746f5d3a8c5a6cd6422b2bc51f6d8cd78a))
* **ui:** pick the indentation in one dialog ([a1a9d90](https://github.com/xseman/pando/commit/a1a9d906f867016c5818c86bca8447de72045313))
* **ui:** pin sessions on top of Spaces ([021d8c4](https://github.com/xseman/pando/commit/021d8c41b1034f843af14bf13b20c554f9faae7d))
* **ui:** resume a conversation from a worktree in Spaces ([888c6fe](https://github.com/xseman/pando/commit/888c6fe2b33f6dbb205d592fa1ef76ffc27df9f3))
* **ui:** resume from Spaces' header ([b0337a7](https://github.com/xseman/pando/commit/b0337a7fa3356513912e69e3484f2b090ac489b2))
* **ui:** reveal the editor's file in Explorer ([5e5299c](https://github.com/xseman/pando/commit/5e5299c90e7c3c069d8e07146036848ae7240c8a))
* **ui:** rule the inline References off the code around them ([ab56491](https://github.com/xseman/pando/commit/ab5649161ba26250ec15333e9246a79eb45791f7))
* **ui:** say in the merge dialog when a pull request's checks fail ([651060e](https://github.com/xseman/pando/commit/651060e0fbb1d0ad08ec687e2fbf71383db82b74))
* **ui:** sessions as tabs in the editor strip, dragged out to dock ([7c46580](https://github.com/xseman/pando/commit/7c46580b58fe7d30fc0f801a8fc78cbad3f501fb))
* **ui:** set Spaces' Pinned apart by one heavy border, no resize ([d9d641a](https://github.com/xseman/pando/commit/d9d641a1a37fe37b591292550d4824d9eb90f88e))
* **ui:** Settings as a tab, a Manage menu under the gear and F10 ([98c4d27](https://github.com/xseman/pando/commit/98c4d27dd97204a27324fb057fff8b40633bb867))
* **ui:** show a cut session name whole in a tip ([2ce07e6](https://github.com/xseman/pando/commit/2ce07e63cb4056f82102ce3bb0cc687afa92b9e3))
* **ui:** show a GitHub page's button tips by the pointer ([1fbdc4f](https://github.com/xseman/pando/commit/1fbdc4f0730e4c216116093871231a7c5f4b1ff5))
* **ui:** show an agent's state on a tab or terminal that runs it ([7231ea7](https://github.com/xseman/pando/commit/7231ea705563e9c3d6469948a84db33741b3ca39))
* **ui:** show the language server's hover and parameter hints ([43f2532](https://github.com/xseman/pando/commit/43f2532bcd558cd1ca1f9dc300e5e80a311bcd5a))
* **ui:** show the one last used when the session and the file share the editor ([ddace10](https://github.com/xseman/pando/commit/ddace10c3dc68e3e1b02b0bbd6bd659c53823cc1))
* **ui:** show the Spaces pin button on hover only ([70ced37](https://github.com/xseman/pando/commit/70ced37e8b19719fe9252b2936de4205dc628816))
* **ui:** sleep and wake sessions from Spaces ([66a17af](https://github.com/xseman/pando/commit/66a17af86b82f1b99c7742e6b30e58833aa7ff98))
* **ui:** soft panel frames and column dividers in panel_border ([10fe745](https://github.com/xseman/pando/commit/10fe745da6570c6b3d75b2e0cb03915fc28cb131))
* **ui:** step through a diff's changes and files ([e2af73d](https://github.com/xseman/pando/commit/e2af73dbb4cefa7fa1966ad010c9ed61426edec2))
* **ui:** take the light theme's colors from Simple Light ([9b05f50](https://github.com/xseman/pando/commit/9b05f50fcec395ee4e1eacc1cc3b566ac780366c))
* **ui:** turn a working session's ◐ like a spinner ([a4d270d](https://github.com/xseman/pando/commit/a4d270d0cc8965d984562b1d886655dc3c258862))


### Bug Fixes

* **daemon:** broadcast sessions when viewing clears attention ([652a352](https://github.com/xseman/pando/commit/652a35200e0c85c21ed0ff1550a187f1f650a910))
* **daemon:** forget what a removed workspace had open ([acdf94c](https://github.com/xseman/pando/commit/acdf94c4e76b7a9066e11ecd5c7841f1fe360ef7))
* **daemon:** keep a session running until it first prints ([d9fb70e](https://github.com/xseman/pando/commit/d9fb70eef71518f25f1d3c363eb6e0aaaa44ca69))
* **daemon:** keep a session running while its agent streams output ([0700250](https://github.com/xseman/pando/commit/0700250e7961b18b3a4b262cc8b0b7020bdd1bf6))
* **daemon:** order Spaces by input and status, not output ([b93888f](https://github.com/xseman/pando/commit/b93888fe7e91c60987ef79e317a5d9f639577e55))
* **daemon:** stop the jobs of a killed session's Terminal shells ([7e0c393](https://github.com/xseman/pando/commit/7e0c39305d454d8e07942d3c9d4a3fd83cceee2d))
* **ui:** click Source Control's and Search's buttons where they are drawn ([79cee96](https://github.com/xseman/pando/commit/79cee96b2dc6cdcc3ddb043d886f16288ac7a87b))
* **ui:** draw indent guides over render_whitespace's marks ([b280ef9](https://github.com/xseman/pando/commit/b280ef98446f99c8756bdacef733ffe5525468a3))
* **ui:** fit a row whose keycap emoji outmeasures its truncation ([49750ec](https://github.com/xseman/pando/commit/49750ecbdc42f65fb1dc30c58721159bd5429c8d))
* **ui:** fit hint rows, menus by key at the cursor, tidy boxes ([913ec73](https://github.com/xseman/pando/commit/913ec73e68f0cebbc379ac42516122e9cc5ba132))
* **ui:** flash one line of a multi-line error ([6706218](https://github.com/xseman/pando/commit/67062184f39e48fed3abd8dd5c56eaf03c4394c8))
* **ui:** hints under a box, edited tables pinned, split diffs placed ([81eb06a](https://github.com/xseman/pando/commit/81eb06a43ef0b4999c48c91a0ab1a9bfbf625e24))
* **ui:** indent Source Control's files past their folder as VS Code ([be4c234](https://github.com/xseman/pando/commit/be4c234995378a43c43d5e91ae0877dbdc27e552))
* **ui:** keep a box's rows the window's width over wide runes ([1920fb2](https://github.com/xseman/pando/commit/1920fb26449d86afd34c3e1b31c2064e07a9c298))
* **ui:** keep a morph as wide as its new text, and shorter ([2196cba](https://github.com/xseman/pando/commit/2196cba7639f4b264cd41b2adf56a8ae19c9969e))
* **ui:** keep a side-by-side selection on one half ([1a92321](https://github.com/xseman/pando/commit/1a9232193851790219ebd50ed87bc6672a288de8))
* **ui:** keep a status bar item's tip off the bar in a framed layout ([1b232bf](https://github.com/xseman/pando/commit/1b232bf02fdf8bf1b36f8a5a3a2d1060888e6aff))
* **ui:** keep a worktree's maximized session when switching back to it ([44cce28](https://github.com/xseman/pando/commit/44cce2830fedd13b0de82c873030e627a1edad26))
* **ui:** keep emoji the renderer measures narrower from shifting rows ([8e05c76](https://github.com/xseman/pando/commit/8e05c7659a2e1f8a3d5f7a01d6e79d2bada35575))
* **ui:** keep problems squiggled on a selected side-by-side row ([204f553](https://github.com/xseman/pando/commit/204f5539381ffba37585a78f962dc30b7eb75d6e))
* **ui:** keep sidebar chips, buttons and headers whole when narrow ([542eee2](https://github.com/xseman/pando/commit/542eee201f2a785a8f348e596ae6b14d00b980fa))
* **ui:** keep table columns whole and pending SQL readable ([d967f96](https://github.com/xseman/pando/commit/d967f9601206e7eb2d1b3714dbf3de268330f00d))
* **ui:** keep the columns while a divider is dragged on a narrow screen ([b5e0ba5](https://github.com/xseman/pando/commit/b5e0ba588d4e8400bbd94e60502f53a5c4448838))
* **ui:** keep the references peek's match and line in view ([af00562](https://github.com/xseman/pando/commit/af005624dfb65cfe95011132997e80af257077d7))
* **ui:** keep unsaved edits when an open file is opened at a line ([f48e092](https://github.com/xseman/pando/commit/f48e092e406a1bbb06f7b063c25e2b169be74e9b))
* **ui:** leave an editor clean when undo returns to the saved text ([a151377](https://github.com/xseman/pando/commit/a151377990361bac2677b1b359ce9c1fabbfc40a))
* **ui:** leave the Commit button alone while other git work runs ([b79e616](https://github.com/xseman/pando/commit/b79e616c07376dec937f1dbc32eaae58698fbead))
* **ui:** let a tip follow the pointer from button to button ([a3c7cbc](https://github.com/xseman/pando/commit/a3c7cbc0abec2742f46a36061994f6579178fc8f))
* **ui:** light the cursor's word in pando's own blue again ([7238586](https://github.com/xseman/pando/commit/72385861627419c0b98118f4278ec00d9e8714ae))
* **ui:** place, size and paint overlays as the demos expect ([5fd8242](https://github.com/xseman/pando/commit/5fd824220355df9768da42bd2364281f72dcb723))
* **ui:** put a tip away on a click's release, and name as the palette does ([bf83c54](https://github.com/xseman/pando/commit/bf83c540e86a25311fb39c55092994f4c9e595af))
* **ui:** put the cursor back on esc only in the file it came from ([98775a2](https://github.com/xseman/pando/commit/98775a2253395ba169b3833bd1e27fa4023df97b))
* **ui:** quiet loading tabs, clearer hints, colors and joints ([599b7dc](https://github.com/xseman/pando/commit/599b7dcac01f3beb43b4bbd389e3eca3636dfa08))
* **ui:** quiet suggestions in comments, tidy diffs and their dialogs ([9741845](https://github.com/xseman/pando/commit/9741845de6df1f81a12bc449f2963e56c7a37175))
* **ui:** raise the quick diff's buttons under the mouse ([c17a313](https://github.com/xseman/pando/commit/c17a313e1c0ea2742e7697902dd3c9935bd26de9))
* **ui:** reveal a change's file in Explorer, over Spaces too ([e3f8c35](https://github.com/xseman/pando/commit/e3f8c35711a5c7ef3a59808d6d2b6a89834bbecd))
* **ui:** say 1 minute ago, not 1 minutes ago ([0e1e927](https://github.com/xseman/pando/commit/0e1e9279d93f05bcb2317a417cd022b720703bac))
* **ui:** stage or revert the cursor's row in a side-by-side diff ([0dc7de4](https://github.com/xseman/pando/commit/0dc7de44ad16de8f044d4f7e27d08734a1a39972))
* **ui:** take M-p in Search's boxes for Preserve Case ([71b7a22](https://github.com/xseman/pando/commit/71b7a220ea87651155a3d7215b0281cbcb9dd3e7))
* **ui:** turn a plain shell's ◐ only while a command runs, on the clock ([2fdaf3e](https://github.com/xseman/pando/commit/2fdaf3e6ceef10c3af56d77d49d6e0c90325ef13))
* **ui:** V-LINE selection, diff follows staging, diff line numbers ([24aad0b](https://github.com/xseman/pando/commit/24aad0bb6fa4cb53e597c715c6933b4f3c6e72ca))
* **ui:** visual mode's own hints, the placeholder dissolves in its color ([24b65a3](https://github.com/xseman/pando/commit/24b65a30b30ac3bfd631a83dd45b64c562c8a833))


### Performance Improvements

* **daemon:** keep a session's scrollback as rendered rows ([f0799d0](https://github.com/xseman/pando/commit/f0799d0dfbb007c712b0b6992bd86dc98dbb9a02))
* **git:** read status in one walk, and back off on slow worktrees ([8e8166a](https://github.com/xseman/pando/commit/8e8166a1578bda4c58ff41460b7b95f5df0e74ab))
* **ui:** draw a frame with less work ([73e3318](https://github.com/xseman/pando/commit/73e33188fc64a829a47a1e1179d7279e1509f8f6))
* **ui:** draw only the visible window of a long line ([10e65ae](https://github.com/xseman/pando/commit/10e65ae94a53ee485b6824acb722240d05961643))
* **ui:** keep editing large Markdown files responsive ([638ad7d](https://github.com/xseman/pando/commit/638ad7dc06e4f2f89c195190e15ed1f67dda85aa))
* **ui:** look up a session's links in linear time ([5693a37](https://github.com/xseman/pando/commit/5693a37bd17e3ba7e6fe4a6768d9891a2dbb15bb))
* **ui:** paint text from the escapes kept per style ([960b599](https://github.com/xseman/pando/commit/960b5995954a191fa62941fa406516749f7eeab0))
* **ui:** reuse the frame after events that change nothing ([b0538e0](https://github.com/xseman/pando/commit/b0538e043b249c21c0fd62ca251d79c370fc8cd9))
* **ui:** type in large files without matching lexers again ([028eb74](https://github.com/xseman/pando/commit/028eb745153fc89dc5e20d549a416f312954b9b4))


### Documentation

* **config:** describe spaces_project_sort by input and status ([da5d282](https://github.com/xseman/pando/commit/da5d282c83c6804f65865d616a3191df46e1cef8))
* **demo:** cut tui's waits for blocked and done together ([6f61dbe](https://github.com/xseman/pando/commit/6f61dbe4b441bf114eaadd335ab648059e598361))
* **demo:** drop the CLI GIF and re-record the rest ([1730077](https://github.com/xseman/pando/commit/1730077b8434e951863daba3f2c0bb2f37145281))
* **demo:** drop the CLI recording ([82f097d](https://github.com/xseman/pando/commit/82f097d6a5d0b25eff3a7d1d80a52e7b08edbf04))
* **demo:** end tui on the session, the committed diff closed ([80d2c56](https://github.com/xseman/pando/commit/80d2c56e4dbc7e5aaec337b4985abe193904ae91))
* **demo:** give each step the time and room it needs ([1c5f500](https://github.com/xseman/pando/commit/1c5f50018f2178f063b60215dc718d33e8b05e5a))
* **demo:** give lsp's sidebar the cell Source Control's name needs ([ea7ad7e](https://github.com/xseman/pando/commit/ea7ad7ea36e36e8cb441fbba9468f95bbb4e3c70))
* **demo:** hold Pending SQL, end github before its message clears ([3b72d35](https://github.com/xseman/pando/commit/3b72d356d42344fe7bf2a6bd3df67443267dd169))
* **demo:** leave vim's insert mode with one esc ([b9357f6](https://github.com/xseman/pando/commit/b9357f60fcfa16157de8bb2d1b3fde42dc57fc5a))
* **demo:** make every tape record what it says ([ff7a68f](https://github.com/xseman/pando/commit/ff7a68f4bb05f37bba8b7f47598b5e052513f776))
* **demo:** re-record every tape ([7c435a3](https://github.com/xseman/pando/commit/7c435a3a989a5a960b2643eeeb672a08b4472e53))
* **demo:** re-record the GIFs with the panel, inline references and session tabs ([85127eb](https://github.com/xseman/pando/commit/85127ebecdafdea25d8ad58db6aa2749853fccf1))
* **demo:** record the Databases view ([0b157ae](https://github.com/xseman/pando/commit/0b157ae295aa5ad394ab92c9313c04caec85936c))
* **demo:** record with a steady cursor ([e9a2179](https://github.com/xseman/pando/commit/e9a217992fee39b361beb0744e5852a35a0f0d38))
* **demo:** say what CursorBlink holds still ([c6c2f75](https://github.com/xseman/pando/commit/c6c2f7565b739b8fd6138fdeeca3ab32f3aac4d1))
* **demo:** settle lsp's start and tui's idle, trim diff's focus step ([9e2fb7d](https://github.com/xseman/pando/commit/9e2fb7de02aec5805e59bf92dee84abf97fc6d4c))
* **demo:** wait for two agents running, not all three ([50402d8](https://github.com/xseman/pando/commit/50402d80e207fbd32ad9d96830c1b15c463156b1))
* describe the quick diff as a zone under its change ([20dd781](https://github.com/xseman/pando/commit/20dd78146dd535f7c30cf02ca04e67f89b7745b8))
* session sleep ([69b5fc1](https://github.com/xseman/pando/commit/69b5fc1d27aaa14825acd501c5920ab37bbce8f5))


### Maintenance

* run the database tests against Postgres and MariaDB ([baf34f3](https://github.com/xseman/pando/commit/baf34f3bc0e27a0b087bb2a2c60ecf455a060a70))
* **ui:** name the two-way choice and the tip's wake plainly ([9c9ce39](https://github.com/xseman/pando/commit/9c9ce39a8e233b0d5fb8b2424f108dfa998f2b74))
* **ui:** remove session tabs ([a9c1a83](https://github.com/xseman/pando/commit/a9c1a8303621eeaa2ba2ccf8e3e258ac6a447ef6))
* **ui:** share the Explorer's active indent guide ([3f8119a](https://github.com/xseman/pando/commit/3f8119a924930d26e18b516d4d0e7881c69439c5))


### Testing

* add benchmarks, allocation budgets and profile targets ([d49c44c](https://github.com/xseman/pando/commit/d49c44cea0851b9cfff6e0da538f0b09a26613c4))
* **ui:** drive the model with a chaos monkey ([d6e176d](https://github.com/xseman/pando/commit/d6e176dda58c7ec1d4dce3156a240378243dae82))
* **ui:** drop the view before renaming the table it reads ([e051062](https://github.com/xseman/pando/commit/e051062ff39c0f965a6b418fbf9d12e956573fb0))
* **ui:** keep the UI tests off the person's own daemon ([140c41d](https://github.com/xseman/pando/commit/140c41db38ddf0ed41fc1a5ff102a6f4ebcad034))
* **windows:** wait for the nested daemon's lock before removing its dirs ([09c9a97](https://github.com/xseman/pando/commit/09c9a97813cc3d04d75a0dcd6c131922d2192b43))

## [0.5.0](https://github.com/xseman/pando/compare/v0.4.0...v0.5.0) (2026-10-09)


### Features

* a new session runs a terminal or an agent profile ([612cec7](https://github.com/xseman/pando/commit/612cec7c0d51a57bf015dff097453ba0787dd3c6))
* a session running a shell command shows as shell ([d544a00](https://github.com/xseman/pando/commit/d544a00d5f573089fbebac85971caae4ab369553))
* **daemon:** session.screen reports the cursor style the app asked for ([b5c170c](https://github.com/xseman/pando/commit/b5c170c281b2dbb2726bf1f9bd213db8a9275985))
* pando builds and runs on Windows ([#16](https://github.com/xseman/pando/issues/16)) ([20368fb](https://github.com/xseman/pando/commit/20368fb61091e0ea3ce4e738d76a9a36b94589c5))
* **ui:** ↑ and ↓ in the message box walk the commit messages ([6554c42](https://github.com/xseman/pando/commit/6554c42a1d6a1fcce34c51dfb45346fdfb0b031a))
* **ui:** a + after a project's or a worktree's name starts a session ([b020a1a](https://github.com/xseman/pando/commit/b020a1a147812895e3762fe27e2135dab771951f))
* **ui:** a click away closes an empty filter ([88c3e3a](https://github.com/xseman/pando/commit/88c3e3a3fa93ae80150b03da75e08ffba8c33ffb))
* **ui:** a click on a session row opens its tab with the news ([aac7c1c](https://github.com/xseman/pando/commit/aac7c1c826c720c6014e3739e1e9d8512e6ed2f1))
* **ui:** a drawer commit shows its whole message on hover and copies it ([e74a32e](https://github.com/xseman/pando/commit/e74a32e4efd86a1048bc8b9abcd6077ed1cf33f5))
* **ui:** a file clicked open takes the preview tab until it is kept ([1784579](https://github.com/xseman/pando/commit/178457963f4576be738d4f73977cd6ac053469c0))
* **ui:** a file's diff shows the whole file with z ([e9111c5](https://github.com/xseman/pando/commit/e9111c5b2df0923949313cbefcd6afb8eb7b5a14))
* **ui:** a new branch's name is sanitized as VS Code does ([e270e88](https://github.com/xseman/pando/commit/e270e88719c6db2a9ac33c6a53ddcd15446d0d3c))
* **ui:** a new session runs an installed agent, never a bare shell ([fd0a4ff](https://github.com/xseman/pando/commit/fd0a4ff5844fd8a7c23e59db132a94a3a4382f9c))
* **ui:** a session's Spaces row counts its tabs ([b2256af](https://github.com/xseman/pando/commit/b2256af096e511f9636bb487cd88eb91db46d784))
* **ui:** a Spaces drag marks the drop with a tinted row between rows ([4740bfd](https://github.com/xseman/pando/commit/4740bfd89086678865d798c0be82f49dca0c4a3f))
* **ui:** a Spaces drag marks where the row lands, moves it on release ([7a7ff17](https://github.com/xseman/pando/commit/7a7ff17d11c0fdb7a6d95aa521f9e499537b525b))
* **ui:** a tab under the mouse tints in hover_bg ([b614371](https://github.com/xseman/pando/commit/b614371d4f28fb5ffb2f4310a2d2bb24d724b2d6))
* **ui:** an unfolded space goes last among the open ones ([3863ceb](https://github.com/xseman/pando/commit/3863ceb795a4fdc7a7f6f9ca983cad2c105f6792))
* **ui:** draw session and terminal tabs like the editor's ([ea0476c](https://github.com/xseman/pando/commit/ea0476c6a7dab86550084621229dfd5a9010ccc4))
* **ui:** give the session's tab strip the buttons and a rule, drop its header ([a233865](https://github.com/xseman/pando/commit/a23386581fbac71ea985344dd9cb188b8117b3d6))
* **ui:** give the Terminal panel's strip the buttons and a rule ([540e6c9](https://github.com/xseman/pando/commit/540e6c9a5c948fb2a870bfbc30cfff561eb8f6cd))
* **ui:** group the Spaces and session context menus by action ([628fffa](https://github.com/xseman/pando/commit/628fffa1b3022cd2d7cc305c56d0e594422c2a73))
* **ui:** label the Spaces hover buttons ([374910f](https://github.com/xseman/pando/commit/374910f6d6ceb132613a5da6a7005d31f9871170))
* **ui:** light the Terminal's sash on the rule under its strip ([8b2577a](https://github.com/xseman/pando/commit/8b2577a9bd107f07dad8886d895bd718a99a4cdf))
* **ui:** list recently opened files first in quick open ([41f8d8c](https://github.com/xseman/pando/commit/41f8d8c5a2be5d54308b85ae24c862591c0f7943))
* **ui:** maximize a session stretched over the editor ([7f6c6fe](https://github.com/xseman/pando/commit/7f6c6feb7a77892b1aa97cf9b0d6f278ec0e4ae7))
* **ui:** maximize the session or the file over the editor area ([d36a69d](https://github.com/xseman/pando/commit/d36a69d2f9020f592594d8d4cd168f2ce0261c3c))
* **ui:** raise the active tab's close button under the mouse ([b603443](https://github.com/xseman/pando/commit/b6034436735bf151a72d7840fc91a975e069f9ad))
* **ui:** sort Explorer files by type, from its menu or explorer_sort ([6571271](https://github.com/xseman/pando/commit/65712712b12c84197b51b4ebb43cfd6844ad5adc))
* **ui:** Source Control drawers stack like Spaces' projects ([0bdfb5b](https://github.com/xseman/pando/commit/0bdfb5b2efcab27e75c1fa1efa16262716d2f254))
* **ui:** Source Control's context menu comes in groups ([405010f](https://github.com/xseman/pando/commit/405010fca4220248f1a9aa2d0fcbe0d62f01223b))
* **ui:** Spaces sorts projects manually or by their last output ([2a7b2b7](https://github.com/xseman/pando/commit/2a7b2b79c8c18bfbaa4a169edc4398dd83bfee0e))
* **ui:** text boxes framed in a thin line, the accent while typing ([84d8f89](https://github.com/xseman/pando/commit/84d8f89bca894abb48bd5bbb4e2b70faca7c7dbc))
* **ui:** the Commit button greys out until something is staged ([d8f8ec1](https://github.com/xseman/pando/commit/d8f8ec1b934490a4d31be05ee0c0848cc8e022de))
* **ui:** the Compare drawer lists the files a commit or a pull request changed ([200ca0a](https://github.com/xseman/pando/commit/200ca0a459125c0cea047fb43f4b375eda251037))
* **ui:** the Compare drawer's ✕ drops the comparison ([23e01fb](https://github.com/xseman/pando/commit/23e01fbf5817773c2bcce513165a62fe5c507cc7))
* **ui:** the cursor is the terminal's, in text boxes and sessions too ([7b26e8b](https://github.com/xseman/pando/commit/7b26e8b03467cb5725b4c80966dc829789425df9))
* **ui:** the message scramble settles once, then only its dots pulse ([6f14f98](https://github.com/xseman/pando/commit/6f14f985e9053a5d88f8a79cc9b027f47814e389))
* **ui:** the Settings modal groups its toggles under headings ([e61ea0c](https://github.com/xseman/pando/commit/e61ea0c192a93df3932b10ef4bbf45bcbf2cb06d))
* **ui:** tint the + button of the session and terminal strips on hover ([dacf6aa](https://github.com/xseman/pando/commit/dacf6aaa31e860e95f6eef92f0546cb2de833e3c))
* **ui:** VS Code style editor tabs, breadcrumbs and buttons in the strip ([3504339](https://github.com/xseman/pando/commit/3504339d37c34110318c1d0d8f68a9a25b5ac513))


### Bug Fixes

* **daemon:** wait for a shell to be listed before handling its exit ([7a58287](https://github.com/xseman/pando/commit/7a58287d335e55b74ee2815e945530c3e5d4be17))
* **ui:** a drawer line's menu leaves out View as Tree and Collapse All ([36d9c18](https://github.com/xseman/pando/commit/36d9c18a57228cb386b0e3bbc24a4c516b64132f))
* **ui:** a selected session row pulses for its tab's new state ([a8485b1](https://github.com/xseman/pando/commit/a8485b1ef7044f81f8c8f5e29affbb2a9dd45a7a))
* **ui:** each project keeps its own Compare drawer comparison ([449fa09](https://github.com/xseman/pando/commit/449fa0973c39a139d62300ff7b4b961ec1034a6e))
* **ui:** key hint columns fit their widest key and description ([4b71e64](https://github.com/xseman/pando/commit/4b71e6432b592555fdf18245079ab7a68f98eb75))
* **ui:** only an agent's tab shows a status glyph ([438cb16](https://github.com/xseman/pando/commit/438cb167bcfe1876d60674ee8c0aa49270721422))
* **ui:** the commit message keeps its color without focus ([fbf9008](https://github.com/xseman/pando/commit/fbf9008cd8810281223337ce687442a4e0ddebde))


### Documentation

* **demo:** re-record the GIFs with the new tabs, strips and breadcrumbs ([f7c29f7](https://github.com/xseman/pando/commit/f7c29f77eef87635f6e5446fa6ea52bed11bf4cf))
* **demo:** run the demo's claude in a config directory of its own ([75cd179](https://github.com/xseman/pando/commit/75cd1793ac14249873f8a79329e95d73df9c27b4))
* **readme:** lay the tour out as a two-column table of GIFs ([fa4c1c3](https://github.com/xseman/pando/commit/fa4c1c3edaf2e180608e0979392872e8fb620faf))
* **readme:** move install section before features ([bb53ef8](https://github.com/xseman/pando/commit/bb53ef82fc43e7d17a10a8f379dee2d7aafcde2c))


### Maintenance

* run make test on macOS ([#17](https://github.com/xseman/pando/issues/17)) ([e0e94f0](https://github.com/xseman/pando/commit/e0e94f0a6ab46e8ec459ebbea151e8a08b248c82))


### Testing

* the e2e session picks a harness of its own ([9c5d84a](https://github.com/xseman/pando/commit/9c5d84aaf7c8299d64794eed27ef570740a44585))

## [0.4.0](https://github.com/xseman/pando/compare/v0.3.0...v0.4.0) (2026-10-02)


### Features

* **daemon:** a shell command under an agent reads running ([d5844e5](https://github.com/xseman/pando/commit/d5844e5d2ae0a41603f72f2b21a8f3326b947e21))
* **daemon:** session.move reorders a session's tabs ([15d5f21](https://github.com/xseman/pando/commit/15d5f215c71f1d0101ee439addc4bae30915f699))
* **scm:** Untracked Changes discards, deleting the files after asking ([f1a9103](https://github.com/xseman/pando/commit/f1a9103fc7f784d111fd9c80ddbd2384f56af2b7))
* **ui:** a faint border parts the activity bar from the view ([04ccf0f](https://github.com/xseman/pando/commit/04ccf0f8409af48f4c12c9cf04e4d3103796a520))
* **ui:** a folded project tops the folded list and unfolds to its place ([1a3c67d](https://github.com/xseman/pando/commit/1a3c67d451c3ec669f3fe8dafd194c6b14cde15c))
* **ui:** a GitHub view where gh is installed ([e73cc6c](https://github.com/xseman/pando/commit/e73cc6c04c2ffc01282dcf79638cd6cc8a987998))
* **ui:** a narrow screen gives the session the editor area and keeps Spaces ([e9c6fe3](https://github.com/xseman/pando/commit/e9c6fe3d9ec7779c596b22645f793993edb5577b))
* **ui:** a pane header that resizes lights as a sash ([ea920b5](https://github.com/xseman/pando/commit/ea920b5df8dabf078d846a96e094231f6a1872f5))
* **ui:** a scrollbar's slider shades under the pointer ([27d17de](https://github.com/xseman/pando/commit/27d17de86d5045815aac6b64cfce9b04f28b2172))
* **ui:** drag a tab along its strip, dropped where a mark shows ([26f515c](https://github.com/xseman/pando/commit/26f515c601eaf93e7271750094e5ed40f3c63cda))
* **ui:** folded projects sit on the Spaces panel's bottom edge ([c42ba1d](https://github.com/xseman/pando/commit/c42ba1d1d498234555455038f45551efd17488da))
* **ui:** folded Spaces projects stay folded across restarts ([988afee](https://github.com/xseman/pando/commit/988afeedee0d04fa5fac9a96b0a9c3c0b3650dda))
* **ui:** Move Tab Left / Right, for editors, session tabs and shells ([8bf7d52](https://github.com/xseman/pando/commit/8bf7d52e35ac79fb26950bf5a02575cabf515e3f))
* **ui:** questions ask with a row of buttons, as VS Code's dialog ([9a940f4](https://github.com/xseman/pando/commit/9a940f4261371e650f9599d90ea568925ac90dd4))
* **ui:** Sort Lines Ascending sorts the selected lines, or the file ([ae2fa3c](https://github.com/xseman/pando/commit/ae2fa3c24e9d514e24621b838b3949d466a2e6a0))
* **ui:** the active tab stands out of its strip ([8bf2ce6](https://github.com/xseman/pando/commit/8bf2ce658fc9ebe72d299ac9828bacae954badc1))
* **ui:** the branch picker groups its matches, the best one first ([232a8fc](https://github.com/xseman/pando/commit/232a8fc4da84783e518ebcd595542daa24b196aa))
* **ui:** the open view's icon hides its sidebar, leaving the activity bar ([baaff89](https://github.com/xseman/pando/commit/baaff89fcfeb4b1e2ed5dbad6a8640ea4ca9fb04))


### Bug Fixes

* **daemon:** a background shell under an attached claude job reads running ([e3ff97e](https://github.com/xseman/pando/commit/e3ff97ea3e1233c48d560707da6101986a5967a0))
* **daemon:** a claude permission prompt in a narrow column reads blocked ([37dd157](https://github.com/xseman/pando/commit/37dd1577667fc8b7aa4287ab9502bee54d907b05))
* **daemon:** a claude session with a live subagent reads running ([18a08d1](https://github.com/xseman/pando/commit/18a08d1e47afff89a0b581b17709bd099bb2ac7f))
* **daemon:** a worktree a gone claude locked can be deleted ([0a8d1f3](https://github.com/xseman/pando/commit/0a8d1f3eeae0e7a4a4bd1eceb6d4d1ca1f904cf3))
* **daemon:** an agent run as its session resumes in place of a fresh one ([3358680](https://github.com/xseman/pando/commit/3358680a827199645c5b5f7de0958a0049902196))
* **daemon:** session input reaches the app in the order it was sent ([8e93c3b](https://github.com/xseman/pando/commit/8e93c3ba67e9dc9cc60fb23c4e3bcb4ce4cbd1d9))
* **ui:** a second click on a session in Spaces leaves no row selected ([eaa9a22](https://github.com/xseman/pando/commit/eaa9a2210ff22af18f33a650a9309b076b8351ba))
* **ui:** ctrl+v pastes into a find box and every other text box ([c64ecfe](https://github.com/xseman/pando/commit/c64ecfe22415f27a7287ff83e6aebe0ed0525346))
* **ui:** pgup and pgdn page a terminal's scrollback ([00c59df](https://github.com/xseman/pando/commit/00c59dfafbee725aea4ca565375e73762f35c850))
* **ui:** pgup and pgdn page the Spaces and Search lists ([35528b2](https://github.com/xseman/pando/commit/35528b28e93c25f693b5ca1eae5a5e58ed74a6e8))
* **ui:** the help lists alt+, alt+. for back and forward ([bd3b678](https://github.com/xseman/pando/commit/bd3b6786788967858d7377aa442459186847e8ca))
* **ui:** the Spaces selection stays on its session when the list re-sorts ([7b49a3f](https://github.com/xseman/pando/commit/7b49a3fb1ba68c08e180ead82e5f6ef7e3cd1443))


### Documentation

* a shorter README and a user guide, every doc terse with diagrams ([c3b0cd0](https://github.com/xseman/pando/commit/c3b0cd07a5dd5a2272183c0c0711b390efdf7964))
* **demo:** re-record the GIFs with every panel on the left ([73a8f10](https://github.com/xseman/pando/commit/73a8f10099231ec6a0f12d7a9f18f2f7e3daf58a))
* **demo:** record the GIFs light in a blue gradient, with a README still ([09bfdae](https://github.com/xseman/pando/commit/09bfdae4229ff8caea14cc6602b3ea19e6efde45))
* re-cut the demo GIFs around what pando is for ([dd87f64](https://github.com/xseman/pando/commit/dd87f64d6a216f1980af3865dc24816fd23d2615))
* **skill:** pass a message to another session, after proving the target ([71b8402](https://github.com/xseman/pando/commit/71b84020cc089e309ada672195571d800d18037a))
* trim the README, fix what went stale in docs/ ([e6fbfc8](https://github.com/xseman/pando/commit/e6fbfc8bcd9739526de2123c05ccf6e43f44011c))

## [0.3.0](https://github.com/xseman/pando/compare/v0.2.0...v0.3.0) (2026-09-27)


### Features

* claude resumes as a background session, in its own config dir ([569d3cd](https://github.com/xseman/pando/commit/569d3cd8390805ee9f5d697a2a28ac0bae5f8225))
* **config:** word_wrap setting ([fba3d7d](https://github.com/xseman/pando/commit/fba3d7dc282af9ff79a4dd28978806686b3a6e23))
* **daemon:** icons default to ascii ([2079022](https://github.com/xseman/pando/commit/2079022e88ed54d5fdb51abbc4d08907d21292ca))
* every worktree keeps its own session column ([cff757b](https://github.com/xseman/pando/commit/cff757ba21d9993398965f2eb56b26be8a272bd3))
* **ui:** a margin left of a file's line numbers ([d17300a](https://github.com/xseman/pando/commit/d17300abfe1cc4bc5597b56aa77ec2f2df571b76))
* **ui:** a session column dragged nearly off the screen closes ([f4a50ce](https://github.com/xseman/pando/commit/f4a50ce05b6f0d9ed3d40704daaeeb028fe0ec56))
* **ui:** cut, copy and paste files in Explorer ([867df4f](https://github.com/xseman/pando/commit/867df4f5bf2a3733a46e1aa7bab4bf0fac1d0b6c))
* **ui:** double click selects a word, triple click the line ([b40ec20](https://github.com/xseman/pando/commit/b40ec20569b2510f7454f8b381b24a2d434a2169))
* **ui:** drag a session within its worktree ([ff20cde](https://github.com/xseman/pando/commit/ff20cdee6976815ef37ddceea1500d8a041b69d9))
* **ui:** drag a worktree within its project ([a1e5701](https://github.com/xseman/pando/commit/a1e570143a34aa198e4554f05246b6c5d96bc03c))
* **ui:** editor_limit closes the least recently used tab ([a2b469b](https://github.com/xseman/pando/commit/a2b469b005132268ebf3e7aea05886269d59f0a8))
* **ui:** editor.changeIndentation opens the Tab Size menu ([76ab8d8](https://github.com/xseman/pando/commit/76ab8d8bb814d29f1bbeae99f545f88b7bedf838))
* **ui:** find in a session's or the Terminal's scrollback ([2c45c10](https://github.com/xseman/pando/commit/2c45c10f504df3040da11cf608760e4566d14adf))
* **ui:** horizontal scrollbar and a word wrap toggle in the editor ([f7a0e12](https://github.com/xseman/pando/commit/f7a0e12e7c39d163754353dd491a343af95e343b))
* **ui:** light a divider under a resting pointer ([3c96500](https://github.com/xseman/pando/commit/3c965009fb0aa24811e7bfa1657123ad8f00744b))
* **ui:** markdown_width caps rendered Markdown at 80 cells ([a470d5e](https://github.com/xseman/pando/commit/a470d5e14741eda4601e0eef26b39c7fb5140066))
* **ui:** render_whitespace draws spaces and tabs ([69652bc](https://github.com/xseman/pando/commit/69652bc0151efee3cf1bcf5f95b466e2005b85f4))
* **ui:** rendered Markdown in glow's layout ([95c6bec](https://github.com/xseman/pando/commit/95c6bec2924d1c50821729bac421ee5e8249b07b))
* **ui:** sidebar list scrollbars drag as the editor's does ([28e25af](https://github.com/xseman/pando/commit/28e25af1382144fc8bef0df16b4c81ba186aea1c))
* **ui:** source control tints only the status letter, folders get a dot ([cdd322b](https://github.com/xseman/pando/commit/cdd322b239ce4847fb1d17c101fb2691fd58019a))
* **ui:** subtler line numbers, the cursor's line lit ([25e239d](https://github.com/xseman/pando/commit/25e239d05cfbd22315bf3a07a1cd0c9b368362e8))
* **ui:** text effects for names, counts and busy labels ([cc329a7](https://github.com/xseman/pando/commit/cc329a70c6d6d79b0ea1fd53aa43444e690b4c81))
* **ui:** the status bar shows Ln, Col and sets the tab size ([7e62ba3](https://github.com/xseman/pando/commit/7e62ba366b89676e135001a9065d58df4711aae5))
* **ui:** VS Code's context menu in Explorer ([46cda74](https://github.com/xseman/pando/commit/46cda7498f65287356a9ecbb1374079769bbdf96))


### Bug Fixes

* **daemon:** a restart attaches to a background job it read half written ([03cf08c](https://github.com/xseman/pando/commit/03cf08c8476ce281bc503949b20a7dba5716ca7a))
* **daemon:** an attached session is named after its conversation ([a6a0c77](https://github.com/xseman/pando/commit/a6a0c7724aa977114c5c517d139c939356abbb28))
* **ui:** a Commit button with nothing to do is grey, not tinted ([ef4cc79](https://github.com/xseman/pando/commit/ef4cc7934cd2aaf62fa80e99668524cf873690a9))
* **ui:** keep a terminal selection on its text as it scrolls ([cd374f4](https://github.com/xseman/pando/commit/cd374f437546ddfa392825c52a17a4f99ebc199c))
* **ui:** keep the Terminal panel open or shut per worktree ([047e683](https://github.com/xseman/pando/commit/047e683bbd54ba19b9b86074e3800fec9b497cf6))
* **ui:** leave ctrl+j to a session or a shell ([dbcb503](https://github.com/xseman/pando/commit/dbcb50316dd1fdcc52bb154b6a5a2ed7ad9c71d6))


### Documentation

* re-record the markdown, edit, vim and tui demos ([bec15ef](https://github.com/xseman/pando/commit/bec15efd8f4e018d5d704dd70eb74c89e2871e95))
* the icons need only Nerd Font glyphs, not a patched font ([e1e34cd](https://github.com/xseman/pando/commit/e1e34cd56e3125ed48b1ad01ce6df271a5497aa2))


### Testing

* **daemon:** give waitFor 15 s on a slow runner ([526f94b](https://github.com/xseman/pando/commit/526f94be5618085c97626952a1356b74224e4ec1))

## [0.2.0](https://github.com/xseman/pando/compare/v0.1.0...v0.2.0) (2026-09-23)


### Features

* **daemon:** attach to background jobs and keep a session's claude config ([7735b9a](https://github.com/xseman/pando/commit/7735b9a402c90432b1f119f3bb558ca8556c5282))
* **daemon:** resume each session's own conversation ([fb550e1](https://github.com/xseman/pando/commit/fb550e147f39efcc6fee29c1c04510cd47afefc4))
* give every session its own terminal tabs ([b0aea6c](https://github.com/xseman/pando/commit/b0aea6c130067d55b817de887495fcfdec62068a))
* name new worktrees at random, as herdr does ([7522571](https://github.com/xseman/pando/commit/752257158be00d03a43912cfd99f74ac5a057cbe))
* open every terminal in one configurable shell, falling back on bash ([da59ea7](https://github.com/xseman/pando/commit/da59ea7c3edffb5a8a0310426f0434a370259883))
* **scm:** continue a merge with git's prepared message ([d4c0920](https://github.com/xseman/pando/commit/d4c092010d92b5f85d06a54c209699fa596eb9cb))
* **ui:** add VS Code's scrollbar to the editor and terminals ([ee92c13](https://github.com/xseman/pando/commit/ee92c13b575315c4a94b0ada1f2c47a45b39137c))
* **ui:** filter, sort and group Spaces sessions from a view menu ([b3aab72](https://github.com/xseman/pando/commit/b3aab72ad39a1e9f274de31cfc60cb7504b93c46))
* **ui:** frame the tabs of every strip ([4b99378](https://github.com/xseman/pando/commit/4b99378e7b0612247a82e8bf1041c490b3eb19fa))
* **ui:** give every session tabs of its own, as herdr does ([87b4920](https://github.com/xseman/pando/commit/87b4920385c8f5a06ebb69bc22b732181a90b5ed))
* **ui:** keep session tabs inside their space ([6e7062c](https://github.com/xseman/pando/commit/6e7062ce8dd83f96ec61e46c646dfc589b8864f7))
* **ui:** let the focused part own its keys, as VS Code's when clauses do ([4d49dec](https://github.com/xseman/pando/commit/4d49dec6b8e39fceb7d891be70c1f646ae999464))
* **ui:** multi-line commit message box with generate menu ([8488e53](https://github.com/xseman/pando/commit/8488e53e5eaddedb8c6c4f99641e3f7ed7554cbf))
* **ui:** pulse a session's tint until it is clicked ([3a98759](https://github.com/xseman/pando/commit/3a98759e08b2cabcc123737919a250ecabf82553))
* **ui:** select and copy text in terminals by dragging ([f3be4cc](https://github.com/xseman/pando/commit/f3be4cc1747ca82d52088172810686ec9e42cc8e))
* **ui:** split Commit button hover and match the message box's ∨ to it ([50c7eef](https://github.com/xseman/pando/commit/50c7eefb5285a6de800e59042b321250df64ef06))
* **ui:** tell a project's checkout from its worktrees in Spaces ([c983061](https://github.com/xseman/pando/commit/c9830619d4d44094f7e4dbcf149acff811010bc5))
* **ui:** tint sessions that wait or finished unseen ([a391031](https://github.com/xseman/pando/commit/a39103191ced6e366f20408d356ecce5bab9a54b))


### Bug Fixes

* **daemon:** resolve session names in focus ([325cc4d](https://github.com/xseman/pando/commit/325cc4d8ac874792629d672860114a60d94fefc0))
* **daemon:** send modified special keys to the session ([080dff4](https://github.com/xseman/pando/commit/080dff4dae67d5cc9eec3a458efee68c12b828d9))
* **daemon:** stop an agent that lost its terminal before resuming ([0426bc7](https://github.com/xseman/pando/commit/0426bc7daa3316ca22abc298d10db76b790447c3))
* leave the scrollbar and the wheel to an app on the alternate screen ([8bc089b](https://github.com/xseman/pando/commit/8bc089b628b8d4fbd2498d7fb8c8908e86cc5d65))
* **ui:** attach the terminal panel to its shell at start ([9d68885](https://github.com/xseman/pando/commit/9d6888568b23663d0f987ff32054ea6e594dd8ea))
* **ui:** copy to the desktop's clipboard, not only through OSC 52 ([83a9bd9](https://github.com/xseman/pando/commit/83a9bd9251ce6ca8c881789c9efdb59f244e633c))
* **ui:** keep a tab's width when it becomes active ([15c034e](https://github.com/xseman/pando/commit/15c034ec1227f36bb40322625d19bbfb8f8d8565))
* **ui:** keep the active tab on a narrow session strip ([6c629a6](https://github.com/xseman/pando/commit/6c629a61df16beb74e8819ca3ed645dceecdd6cb))
* **ui:** keep the hover under a menu where the right click left it ([4713395](https://github.com/xseman/pando/commit/4713395eb44698f947cab30421c478779f9b6cc1))
* **ui:** paste into a session docked in its own column ([e9d1d08](https://github.com/xseman/pando/commit/e9d1d084b2bfa50d4ae60649e13b6fb81d7da750))
* **ui:** space out Source Control row buttons and widen their hover ([368485c](https://github.com/xseman/pando/commit/368485c0b2e17d6da806242ce0519aa61a18bd58))


### Documentation

* re-record diff, lsp and tui demos ([698102a](https://github.com/xseman/pando/commit/698102a76eb03b5e538582165891ab2d71f26de0))
* re-record the demos with the features since v0.1.0 ([ede5069](https://github.com/xseman/pando/commit/ede506936473cac85d9ce9aa5d48ef66efb5da8e))

## 0.1.0 (2026-09-19)


### Features

* terminal workspace for AI agent sessions ([c3e926c](https://github.com/xseman/pando/commit/c3e926c646dfe4b277fc5e43f1bb4c623c404111))
