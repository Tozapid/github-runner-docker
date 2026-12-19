# GitHub Runner Docker

An application for macOS, Windows and Linux that runs self-hosted GitHub Actions runners in containers. It is controlled from a window and a status bar icon. The interface is native (Go and [Fyne](https://fyne.io)), without a browser or a local web server.

![Runners](docs/runners.png)

<details>
<summary>More screenshots</summary>

![Workflows](docs/workflows.png)

![Statistics](docs/statistics.png)

</details>

- Each job runs in a new container, which is removed afterwards.
- Runners are registered in a repository (`owner/repo`), in an organization (`my-org`), or in all your repositories.
- Workflow runs and jobs are shown with their status, and a notification arrives when a run finishes. The log of a finished job opens in the application, and runs can be cancelled or started again.
- Container engines: Docker, Podman or nerdctl.
- Light and dark themes. On macOS 26 and later the side bar is the system Liquid Glass, on earlier versions it is a translucent material.
- Languages: English, Russian, Ukrainian, German, Spanish and French. The application uses the system language; there is no setting for it.

## Installation

### Homebrew (macOS)

```sh
brew tap tozapid/github-runner-docker https://github.com/Tozapid/github-runner-docker
brew trust tozapid/github-runner-docker # Homebrew 7 and later
brew install --cask github-runner-docker
```

To update, run `brew upgrade --cask github-runner-docker`. The application is not notarized by Apple, so the cask removes the quarantine flag from it.

### Manual

Download the archive from [Releases](https://github.com/Tozapid/github-runner-docker/releases).

- **macOS** (Apple Silicon and Intel): move the application to Applications. The build is not notarized, so remove the quarantine flag: `xattr -dr com.apple.quarantine "/Applications/GitHub Runner Docker.app"`.
- **Windows**: unpack and run the `.exe`. SmartScreen may warn about an unknown publisher.
- **Linux**: unpack and run `make user-install`. OpenGL and a Secret Service (GNOME Keyring, KWallet) are required. GNOME needs the AppIndicator extension to show the icon. Without the icon, launch the application again to open its window.

The application checks for new versions at launch and once a day. It only tells about them and does not install anything. The check can be turned off in the settings.

## Signing in

| Method | Requirements |
| --- | --- |
| With GitHub | Client ID of an [OAuth App](https://github.com/settings/developers) with Device Flow enabled |
| With a token | Classic: `repo`, and `admin:org` for organizations. Fine-grained: Actions — read and write, Administration — write; for organizations also Self-hosted runners — write |
| `gh` CLI | A completed `gh auth login`. For organizations: `gh auth refresh -s admin:org` |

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
- Containers are Linux only: jobs for macOS and Windows do not run.
- For an organization, the queue is read in the 30 most recently pushed repositories.

## Files

The settings (`config.json`), the statistics (`stats.json`) and the log (`app.log`) are in `~/Library/Application Support/github-runner-docker` on macOS, `~/.config/github-runner-docker` on Linux, and `%AppData%\github-runner-docker` on Windows.

## Development

Go (the version is in `go.mod`) and a C compiler are required. Linux also needs `libgl1-mesa-dev xorg-dev libxkbcommon-dev`.

```sh
go run .
go test ./...
ENGINE_TEST=docker go test ./internal/engine # with a real container engine
golangci-lint run
```

CI also runs `shellcheck`, `actionlint` and `govulncheck`.

Texts in the code are English and serve as keys for `internal/i18n/lang/*.json`. A test checks that every text is translated. To add a language, add a file there.

### Release

The first entry of `CHANGELOG.md`, `## vX.Y.Z`, is the release that a merge to `main` makes. The text of the entry becomes the release notes. If that version is already released, the merge releases nothing. A version below the latest release fails the check.

The workflow builds the archives, creates the tag and the release, and updates the Homebrew cask in `Casks`.

Set the repository variable `OAUTH_CLIENT_ID` to let users sign in with GitHub without entering a Client ID.

### Signing for macOS

Without a certificate the application is signed ad hoc. To have it signed and notarized, join the Apple Developer Program and set these repository secrets:

| Secret | Value |
| --- | --- |
| `MACOS_CERTIFICATE` | Developer ID Application certificate with its key, `.p12` in Base64 |
| `MACOS_CERTIFICATE_PASSWORD` | Password of the `.p12` file |
| `APPLE_ID` | Apple account |
| `APPLE_TEAM_ID` | Team ID |
| `APPLE_APP_PASSWORD` | App-specific password of the account |

## License

[MIT](LICENSE). The interface font is [Inter](https://rsms.me/inter/), licensed under the SIL OFL 1.1 (`internal/ui/fonts/Inter-LICENSE.txt`).
