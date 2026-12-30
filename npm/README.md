# @automatio-ai/cli

The command line tool of [Automatio](https://automatio.ai), one AI agent for automation, coding and research.

```sh
npm install -g @automatio-ai/cli
automatio login
automatio run "List the breaking changes in the last three Node.js releases"
```

Or without installing: `npx @automatio-ai/cli read https://example.com`

The first run loads the program for your system from the [GitHub release](https://github.com/automatio-co/cli/releases) and checks it against the checksum in this package. The package has no dependencies and no install script. Linux, macOS and Windows, x64 and arm64.

You need an API key: make one at [automatio.ai/integrations](https://automatio.ai/integrations?tab=api-keys). In CI, set `AUTOMATIO_API_KEY`. All commands, exit codes and other ways to install: [github.com/automatio-co/cli](https://github.com/automatio-co/cli).
