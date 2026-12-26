# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## v0.5.1

### Fixed

- On macOS, a click on the Dock icon did not open a closed or minimized window.

## v0.5.0

### Added

- GitLab: runners for projects and groups of gitlab.com or of your own GitLab, together with those for GitHub. Pipelines and their jobs are shown, with logs, and can be cancelled or started again. Jobs use the images and services from `.gitlab-ci.yml`. Runners have the tags from the settings and also take jobs without tags. **Whole GitLab** adds shared runners for all projects, with the token of an administrator. It needs the Docker engine.

### Changed

- The application is now called Runpier, as it is not only for GitHub: the repository, the commands `brew install runpier` and `brew install --cask runpier`, the program and the folder of the settings. Sign in and enter the settings again after the update; runners of the earlier version have to be removed by hand.
- Runners and their containers are named after the computer instead of `grd-`.
- The settings are divided into GitHub, GitLab, Containers and Application, in the window and in the terminal.
- In the window, **Save** is active only when there is something to save.

### Fixed

- On macOS, a click on a notification opened Script Editor instead of the application. macOS will ask once to allow notifications.
- Two notifications were shown for one new version.

## v0.4.0

### Added

- Protection of runners from the computer they run on: a runner is removed at once, with its job, when somebody connects to its container with `docker exec`, `docker cp`, `docker attach`, `docker export` or `docker commit`, and a notification is shown. It works with Docker while the application is open. It is on by default and can be turned off in the settings.

### Security

- The registration data of a runner is no longer in the settings of its container, where `docker inspect` showed it.

## v0.3.0

### Added

- The application also works in the terminal, on macOS, Linux and Windows, with the same functions and settings as the window. `brew install github-runner-docker` installs a build with the terminal only, for macOS and Linux. In the build with the window, use the option `--tui`.
- `brew install --cask github-runner-docker` also works on Linux.

### Changed

- The window and the terminal share one core (`internal/core`): the life of the application, signing in, the settings and the texts.

### Fixed

- The settings could not be scrolled while the pointer was over a text field.

## v0.2.1

### Fixed

- The application could hang when it was quit while runners were being checked.
- Images were not updated with Docker from Homebrew and Docker Desktop installed together: `docker-credential-desktop` was not found.
- Workflow runs stayed on the screen after "All my repositories" was removed from the settings.

## v0.2.0

### Added

- Own images: choose a Dockerfile in the file dialog of the system or write one in the settings. The application builds it, builds it again after a change, and once a day with the newest runner.
- A separate image for each repository or organization.
- Cache between jobs of one repository for Terraform, npm, pip, Go and the setup actions. Off by default.
- Log of a finished job with the reason of a failure, and buttons to re-run or cancel a workflow run.
- Statistics of jobs for the last 30 days.
- Opening at login, with the status bar icon only.
- The computer stays awake while jobs are running. Optionally, no runners are started on battery.
- Signing and notarization of the macOS application, when the certificate is configured in CI.
- About window with a link to the repository.
- MIT license.

### Changed

- Images are pulled and built in the background, so runners are served meanwhile.
- New application and status bar icons in the style of a workflow graph.

## v0.1.0

### Added

- Native application for macOS, Windows and Linux with a status bar icon and no web interface.
- Single-use GitHub Actions runners in Docker, Podman or nerdctl containers, for repositories and organizations.
- Warm runners that are always ready and cold runners that start when jobs are queued.
- "All my repositories" mode with one common limit of runners. Public repositories are opt-in.
- Status of workflow runs and jobs, and notifications when a run finishes.
- Sign-in with GitHub in the browser, with a token, or through the `gh` CLI, including tokens that expire.
- Warning when queued jobs need labels that the runners do not have.
- Liquid Glass side bar on macOS 26 and later, light and dark themes.
- Interface in English, Russian, Ukrainian, German, Spanish and French. The system language is used.
- Check for new versions at launch and once a day, and on demand in the settings.
- Installation with Homebrew on macOS.
- Log file next to the settings.
