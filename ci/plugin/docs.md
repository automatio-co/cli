---
name: Automatio
icon: https://raw.githubusercontent.com/automatio-co/cli/main/ci/plugin/automatio.svg
description: Hand a task in plain words to an AI agent and use its answer in your pipeline.
author: Automatio
tags: [ai, research, report]
containerImage: registry.gitlab.com/automatio-ai/cli/ci-plugin
containerImageUrl: https://gitlab.com/automatio-ai/cli/container_registry
url: https://github.com/automatio-co/cli/tree/main/ci/plugin
---

# Automatio

Hands a task to an [Automatio](https://automatio.ai) agent and writes its answer into a file of the workspace. The agent can search the web and read pages, so a pipeline can do research, look at a live page after a deploy, or write a report on a schedule.

```yaml
when:
  - event: cron
    cron: weekly

steps:
  - name: news
    image: registry.gitlab.com/automatio-ai/cli/ci-plugin:1
    settings:
      api_key:
        from_secret: automatio_api_key
      goal: Find what changed in Node.js, React and Postgres in the last seven days. List the breaking changes first, each with a link.
      output: news.md
  - name: show
    image: alpine
    commands:
      - cat news.md
```

## Settings

| Setting | Default | What it is |
| --- | --- | --- |
| `api_key` | required | An Automatio API key with **Agent runs** switched on, from a secret |
| `goal` | required | What you want done, in plain words |
| `output` | `automatio-result.md` | The file for the answer. The id of the task goes into `<output>.task-id` |
| `wait_minutes` | `15` | How long to wait. The task itself goes on after that |
| `continue` | | The id of an earlier task to go on from |
| `print` | `true` | Print the answer into the log |

## Set up

1. Make a key at [automatio.ai/integrations](https://automatio.ai/integrations?tab=api-keys) with **Agent runs** switched on. **Max credits per job** limits what one task can spend.
2. Save it as the secret `automatio_api_key`. Do not make it available to pull requests from strangers: their pipeline could spend your credits.

## When the step fails

The step fails when the task fails or is cancelled (exit code 1), a setting is wrong (2), the agent needs an answer from a person (3), or the time is up (4). The log then says how to get the result later.

The answer is written by an AI from what it read on the web. It can be wrong or incomplete, so do not let it decide alone on something you cannot undo, such as a release or a deletion. Do not run the text of the answer as a command.

Prices: [automatio.ai/pricing](https://automatio.ai/pricing). Privacy: [automatio.ai/privacy](https://automatio.ai/privacy). Help: support@automatio.ai or an [issue](https://github.com/automatio-co/cli/issues).
