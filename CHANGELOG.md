# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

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

[Unreleased]: https://github.com/Tozapid/github-runner-docker/commits/main
