<p align="center">
  <img src="assets/icon.svg" width="128" height="128" alt="Runpier">
</p>

<h1 align="center">Runpier</h1>

<p align="center">
  <b>Self-hosted GitHub Actions and GitLab CI runners in containers on your own computer.</b><br>
  A native app for the menu bar, or a single binary for the terminal.
</p>

<p align="center">
  <a href="https://github.com/Tozapid/runpier/actions/workflows/build.yml"><img src="https://github.com/Tozapid/runpier/actions/workflows/build.yml/badge.svg" alt="Build"></a>
  <a href="https://github.com/Tozapid/runpier/releases/latest"><img src="https://img.shields.io/github/v/release/Tozapid/runpier" alt="Release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/Tozapid/runpier" alt="License"></a>
  <img src="https://img.shields.io/badge/platforms-macOS%20%7C%20Linux%20%7C%20Windows-blue" alt="Platforms">
  <img src="https://img.shields.io/github/go-mod/go-version/Tozapid/runpier" alt="Go">
</p>

<p align="center">
  <a href="#installation">Installation</a> ·
  <a href="#gitlab">GitLab</a> ·
  <a href="#terminal">Terminal</a> ·
  <a href="CHANGELOG.md">Changelog</a>
</p>

```sh
brew tap tozapid/runpier https://github.com/Tozapid/runpier
brew install --cask runpier   # window and menu bar icon
brew install runpier          # terminal
```

![Runners](docs/runners.png)

<details>
<summary>More screenshots</summary>

![Workflows](docs/workflows.png)

![Statistics](docs/statistics.png)

![GitLab settings](docs/settings.png)

</details>

Runpier is an application for macOS, Windows and Linux. The interface is native (Go and [Fyne](https://fyne.io)), without a browser or a local web server, and it also works [in the terminal](#terminal).

- Each job runs in a new container, which is removed afterwards. Runners open no ports, and a runner is removed with its job when somebody connects to its container from the computer ([details](#limitations-and-security)).
- **GitHub Actions**: runners for a repository (`owner/repo`), an organization (`my-org`), or all your repositories.
- **[GitLab CI](#gitlab)**, gitlab.com or your own instance: runners for a project, a group, or shared runners for the whole GitLab, with tags.
- Warm runners wait for jobs all the time; cold runners start only when jobs are queued.
- Runners are named after the computer, so it is clear in GitHub and GitLab where a job ran.
- Workflow runs and pipelines are shown with their status, and a notification arrives when a run finishes. The log of a finished job opens in the application, and runs can be cancelled or started again.
- Container engines: Docker, Podman or nerdctl.
- Light and dark themes. On macOS 26 and later the side bar is the system Liquid Glass, on earlier versions it is a translucent material.
- Languages: English, Russian, Ukrainian, German, Spanish and French. The application uses the system language; there is no setting for it.

## Installation

### Homebrew

```sh
brew tap tozapid/runpier https://github.com/Tozapid/runpier
brew trust tozapid/runpier # Homebrew 7 and later
```

Then install one of the two builds:

| Command | Interface | Systems |
| --- | --- | --- |
| `brew install --cask runpier` | Window and status bar icon | macOS, Linux with a desktop |
| `brew install runpier` | [Terminal](#terminal) | macOS, Linux |

To update, run `brew upgrade --cask runpier` or `brew upgrade --formula runpier`. The application is not notarized by Apple, so the cask removes the quarantine flag from it.

On Linux both install the command `runpier`, so choose one of them. The window needs OpenGL, which a desktop usually has; on a server use the terminal. The cask adds the application to the menu of the desktop.

### Manual

Download the archive from [Releases](https://github.com/Tozapid/runpier/releases).

- **macOS** (Apple Silicon and Intel): move the application to Applications. The build is not notarized, so remove the quarantine flag: `xattr -dr com.apple.quarantine "/Applications/Runpier.app"`.
- **Windows**: unpack and run the `.exe`. SmartScreen may warn about an unknown publisher.
- **Linux**: unpack and run `make user-install`. OpenGL and a Secret Service (GNOME Keyring, KWallet) are required. GNOME needs the AppIndicator extension to show the icon. Without the icon, launch the application again to open its window.

The application checks for new versions at launch and once a day. It only tells about them and does not install anything. The check can be turned off in the settings.

## Terminal

The build from `brew install runpier`, and the archives with `tui` in their names, work only in the terminal. They are a single file without graphics libraries, which suits a server over SSH:

```sh
runpier
```

On macOS and Linux the build with the window can do the same with the option `--tui`.

The terminal and the window use the same settings, sign-in, statistics and log, and only one copy can run at a time. The keys are shown at the bottom of the screen. Runners work while the program is open, so keep it in `tmux` or `screen` to disconnect from a server. On a server without a password store, sign in with `gh`: an entered token would be lost after a restart.

What differs from the window: there is no status bar icon and no opening at login, notifications are a sound of the terminal, and a Dockerfile is written in the program from `$VISUAL` or `$EDITOR`.

## Signing in

| Method | Requirements |
| --- | --- |
| With GitHub | Client ID of an [OAuth App](https://github.com/settings/developers) with Device Flow enabled |
| With a token | Classic: `repo`, and `admin:org` for organizations. Fine-grained: Actions — read and write, Administration — write; for organizations also Self-hosted runners — write |
| `gh` CLI | A completed `gh auth login`. For organizations: `gh auth refresh -s admin:org` |

For GitLab, enter the address, which is `https://gitlab.com` by default, and a personal access token with the scope `api`. **Create a token** opens the right page.

An entered token is kept in the system password store, not in the settings file. With `gh` no token is stored: the application asks `gh` for it each time, and `gh` renews expiring tokens itself.

## Warm and cold runners

- **Warm**: this many idle runners are always running, so a job starts at once.
- **Cold**: this many runners can be added when suitable jobs are queued.

At most warm + cold runners work at the same time. While the limit allows, a busy warm runner is replaced with a new one.

### All my repositories

This mode serves every repository that you own. GitHub has no runners for a whole personal account, so the application watches the queues and starts a runner in the repository where a job appears.

- Only cold runners are available, with one limit for all repositories.
- A repository on its own line uses its own settings. This way it can have warm runners.
- Public repositories are not included by default, and archived ones are skipped.
- Each poll reads the 20 most recently pushed repositories, all that have unfinished runs, and 20 of the others in turn. With more than 40 repositories, a job in one that was not updated for long may wait for several polls.

### GitLab

GitLab has its own section of the settings, with the account and the list of projects. Enter a project as `group/project`, or a `group` to serve all its projects. A pasted address of a project works too. **Whole GitLab** adds shared (instance) runners, which serve every project where shared runners are allowed; they are listed in **Admin → Runners**. It needs the token of an administrator, so it does not work on gitlab.com. It can have warm runners too; the queue is read from all projects at once. Warm and cold runners, the cache and the limits are the same as for GitHub, and both can be used at the same time.

- A runner is [GitLab Runner](https://docs.gitlab.com/runner/) with the Docker executor. It takes one job, runs it in containers with the image and the services from `.gitlab-ci.yml`, and is removed. Jobs without an image use `alpine:latest`, or the image entered in the line of the project.
- A runner takes jobs without tags and jobs whose tags it has. Enter the tags in the column **Tags**.
- To keep jobs from going to the runners of GitLab itself, turn off instance runners in the CI/CD settings of the project.
- According to the documentation of GitLab, the token must belong to an Owner of the project or the group.
- Only the Docker engine is supported. The container of the runner controls Docker on this computer; jobs do not, unless **Docker access** is on.
- **Cache** keeps what `cache:` in `.gitlab-ci.yml` stores.

### Labels

A runner has the labels `self-hosted`, `Linux`, `X64` or `ARM64`, and those from the settings. A job is taken only if the runner has all of its labels:

```yaml
jobs:
  build:
    runs-on: [self-hosted, linux]
```

When the application quits, idle runners are removed. Busy ones finish their jobs, and the next launch picks them up.

## Runner image

The runner image is the container image in which jobs run. It contains the GitHub runner and the programs that jobs can call. The default, `ghcr.io/actions/actions-runner:latest`, has few programs: for example, a C compiler and the AWS CLI are not installed.

If jobs need more, write a Dockerfile on top of it, either in the settings (**Write a Dockerfile**) or in a file chosen there (**Dockerfile on disk**):

```dockerfile
FROM ghcr.io/actions/actions-runner:latest
USER root
RUN apt-get update && apt-get install -y --no-install-recommends build-essential pipx && rm -rf /var/lib/apt/lists/*
USER runner
```

The application builds the image, with the directory of the Dockerfile as the build context, and repeats this after every change of the file and once a day with the newest base image. A Dockerfile written in the settings is kept next to them and has an empty build context, so `COPY` from the computer needs a file on disk. Layers that did not change are reused; **Update now** in the settings builds everything from scratch. If a build fails, the previous image stays in use.

The name of an existing image can be entered instead. It is pulled once a day. Each repository or organization can have its own image, entered in its line.

## Cache

Every job starts in a clean container, so it downloads everything again. With **Cache** on, downloads are kept in volumes of the container engine. They are separate for each repository or organization, and a volume is used by one runner at a time, so there can be as many of them as runners working in parallel.

Terraform providers, npm, pip, Go modules and the tools of actions such as `setup-go` use the cache without any changes. A job can keep other files in `$RUNNER_CACHE_DIR`.

A job can leave files for later jobs, so turn the cache on only if you trust everyone who can run jobs in these repositories.

## Power

While jobs are running, the computer does not go to sleep because of inactivity. Closing the lid of a laptop still puts it to sleep. There is also a setting not to start runners on battery; jobs that are running then finish.

## Limitations and security

- **Public repositories.** A pull request from a fork can run foreign code on your computer. Require approval for all external contributors in the Actions settings, or do not use such repositories.
- **Docker access** for jobs is off. It is needed for `docker build`, `container:` and `services:`, but gives a job full control over Docker. It may not be enough for `container:` and `services:`, because paths inside the runner container differ from those of the host.
- **Access from this computer.** Runners open no ports and connect only to GitHub. With **Protect runners from this computer**, which is on by default, a runner is removed together with its job when somebody connects to its container (`docker exec`, `cp`, `attach`, `export`, `commit`), and a notification tells about it. The containers of a GitLab job are protected in the same way, except from `attach`, which GitLab Runner uses itself. GitLab may show an interrupted job as running until its timeout. This works only with Docker and while the application is open.

  It is an alarm, not a wall. A short command can read something before the runner is removed, and whoever administers the computer can read the memory and the disk of containers without these commands. For secrets that the users of the computer must not get, use a separate machine or the runners of GitHub, and prefer short-lived credentials (OIDC) to permanent keys.
- Containers are Linux only: jobs for macOS and Windows do not run.
- Runners are named after the computer, such as `my-mac-1a2b3c4d5e`, both in GitHub and GitLab and for their containers.
- For an organization or a GitLab group, the queue is read in the 30 most recently pushed repositories.

## Files

The settings (`config.json`), the statistics (`stats.json`) and the log (`app.log`) are in `~/Library/Application Support/runpier` on macOS, `~/.config/runpier` on Linux, and `%AppData%\runpier` on Windows.

## Development

Go (the version is in `go.mod`) and a C compiler are required. Linux also needs `libgl1-mesa-dev xorg-dev libxkbcommon-dev`.

```sh
go run .             # the window
go run . --tui       # the terminal
go run -tags nogui . # the build with the terminal only
go test ./...
ENGINE_TEST=docker go test ./internal/engine # with a real container engine
golangci-lint run
```

CI also runs `shellcheck`, `actionlint` and `govulncheck`.

| Package | Purpose |
| --- | --- |
| `internal/core` | Everything that both interfaces share. A setting added to `Fields` appears in both |
| `internal/ui` | The window and the status bar icon |
| `internal/tui` | The terminal |
| `internal/manager` | Decides which runners to start and stop |

An interface implements `core.Frontend` and only draws. The build with the tag `nogui` must work with `CGO_ENABLED=0`, so `internal/core` and `internal/tui` must not import Fyne.

Texts in the code are English and serve as keys for `internal/i18n/lang/*.json`. A test checks that every text is translated. To add a language, add a file there.

### Release

The first entry of `CHANGELOG.md`, `## vX.Y.Z`, is the release that a merge to `main` makes. The text of the entry becomes the release notes. If that version is already released, the merge releases nothing. A version below the latest release fails the check.

The workflow builds the archives, creates the tag and the release, and opens a pull request that updates the Homebrew cask in `Casks` and the formula in `Formula`. The pull request merges itself when its checks pass. The repository has to allow this: **Allow auto-merge** in the general settings, and **Allow GitHub Actions to create and approve pull requests** in the settings of Actions.

Set the repository variable `OAUTH_CLIENT_ID` to let users sign in with GitHub without entering a Client ID.

## License

[MIT](LICENSE). The interface font is [Inter](https://rsms.me/inter/), licensed under the SIL OFL 1.1 (`internal/ui/fonts/Inter-LICENSE.txt`).
