# Plugin for Woodpecker, Drone and Harness

The image `registry.gitlab.com/automatio-ai/cli/ci-plugin` runs one [Automatio](https://automatio.ai) task in a pipeline. For Woodpecker, and for all settings, see [docs.md](docs.md).

Drone:

```yaml
kind: pipeline
type: docker
name: default

steps:
  - name: news
    image: registry.gitlab.com/automatio-ai/cli/ci-plugin:1
    settings:
      api_key:
        from_secret: automatio_api_key
      goal: List the breaking changes in the last three Node.js releases, each with a link.
      output: news.md
```

Harness CI, as a Plugin step:

```yaml
- step:
    type: Plugin
    name: Automatio
    identifier: automatio
    spec:
      connectorRef: YOUR_IMAGE_REGISTRY_CONNECTOR
      image: registry.gitlab.com/automatio-ai/cli/ci-plugin:1
      settings:
        api_key: <+secrets.getValue("automatio_api_key")>
        goal: List the breaking changes in the last three Node.js releases, each with a link.
        output: news.md
```
