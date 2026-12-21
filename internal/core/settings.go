package core

import (
	"errors"
	"strconv"
	"strings"

	"github.com/tozapid/runpier/internal/config"
	"github.com/tozapid/runpier/internal/engine"
	"github.com/tozapid/runpier/internal/forge"
	"github.com/tozapid/runpier/internal/i18n"
)

// Section is a group of settings.
type Section int

// Order of sections.
const (
	SectionGitHub Section = iota // as the Host
	SectionGitLab
	SectionContainers
	SectionApp
)

// SectionTitles are in the order of sections.
func SectionTitles() []string {
	return []string{GitHub.String(), GitLab.String(), i18n.T("Containers"), i18n.T("Application")}
}

// Field is a setting that both interfaces show in the same way. Exactly one of
// Bool, Text and Int is set. Targets, images and signing in are not fields.
type Field struct {
	Section     Section
	Title, Hint string
	Question    string   // asked before a dangerous switch is turned on
	Empty       string   // shown in place of an empty text
	Options     []string // of a text, if it is a choice
	Volumes     bool     // it fills volumes, which ClearCache removes
	SignIn      bool     // it is about the account of the service

	Bool func(*config.Config) *bool
	Text func(*config.Config) *string
	Int  func(*config.Config) *int
}

// Get returns a text or a number.
func (f Field) Get(c config.Config) string {
	if f.Int != nil {
		return strconv.Itoa(*f.Int(&c))
	}
	return *f.Text(&c)
}

// Set changes a text or a number.
func (f Field) Set(c *config.Config, value string) error {
	value = strings.TrimSpace(value)
	if f.Int == nil {
		*f.Text(c) = value
		return nil
	}
	n, err := strconv.Atoi(value)
	if err != nil {
		return errors.New(i18n.T("the polling interval must be a number"))
	}
	*f.Int(c) = n
	return nil
}

// Fields of all settings, in the order of sections.
func Fields() []Field {
	return []Field{
		{Section: SectionGitHub, SignIn: true, Title: "OAuth Client ID", Hint: i18n.T("For signing in with GitHub in the browser"), Empty: i18n.T("optional"),
			Text: func(c *config.Config) *string { return &c.ClientID }},
		{Section: SectionGitHub, Title: i18n.T("Public repositories"), Hint: i18n.T("Include them in “All my repositories”"),
			Question: i18n.T("A pull request from a fork will be able to run code on this computer.\nFirst require approval for all external contributors in the Actions settings."),
			Bool:     func(c *config.Config) *bool { return &c.PublicRepos }},

		{Section: SectionContainers, Title: i18n.T("Engine"), Options: append([]string{engine.Auto}, engine.Names...),
			Text: func(c *config.Config) *string { return &c.Engine }},
		{Section: SectionContainers, Title: i18n.T("CPUs per runner"), Empty: i18n.T("no limit"),
			Text: func(c *config.Config) *string { return &c.CPUs }},
		{Section: SectionContainers, Title: i18n.T("Memory per runner"), Empty: i18n.T("no limit, for example 4g"),
			Text: func(c *config.Config) *string { return &c.Memory }},
		{Section: SectionContainers, Title: i18n.T("Docker access"), Hint: i18n.T("Jobs will be able to control Docker on this computer"),
			Question: i18n.T("Any job will be able to control Docker and through it get\nfull access to this computer. Enable this only for trusted repositories."),
			Bool:     func(c *config.Config) *bool { return &c.DockerSocket }},
		{Section: SectionContainers, Title: i18n.T("Protect runners from this computer"), Hint: i18n.T("A runner is removed, with its job, when somebody connects to it: docker exec, cp, attach"),
			Bool: func(c *config.Config) *bool { return &c.Guard }},
		{Section: SectionContainers, Title: i18n.T("Cache"), Volumes: true, Hint: i18n.T("Keeps downloads of jobs: Terraform, npm, pip, Go, setup actions"),
			Question: i18n.T("A job will be able to leave files for later jobs of the same repository.\nEnable this only if you trust everyone who can run jobs there."),
			Bool:     func(c *config.Config) *bool { return &c.Cache }},

		{Section: SectionApp, Title: i18n.T("Start runners at launch"), Bool: func(c *config.Config) *bool { return &c.StartOnLaunch }},
		{Section: SectionApp, Title: i18n.T("Keep the computer awake while jobs are running"), Hint: i18n.T("Closing the lid of a laptop still puts it to sleep"),
			Bool: func(c *config.Config) *bool { return &c.KeepAwake }},
		{Section: SectionApp, Title: i18n.T("Do not start runners on battery"), Bool: func(c *config.Config) *bool { return &c.PauseOnBattery }},
		{Section: SectionApp, Title: i18n.T("Notify when workflows finish"), Bool: func(c *config.Config) *bool { return &c.Notify }},
		{Section: SectionApp, Title: i18n.T("Check for updates automatically"), Bool: func(c *config.Config) *bool { return &c.CheckUpdates }},
		{Section: SectionApp, Title: i18n.T("Polling interval, seconds"), Int: func(c *config.Config) *int { return &c.PollSeconds }},
	}
}

// CommonImageTitle is what a target without its own image uses.
func CommonImageTitle(target string) string {
	if HostOf(target) == GitLab {
		return i18n.T("From .gitlab-ci.yml")
	}
	return i18n.T("Common image")
}

// DefaultImage is the one to start with when an image is entered.
func DefaultImage(target string) string {
	if HostOf(target) == GitLab {
		return config.GitLabJobImage
	}
	return config.DefaultImage
}

// HostOf tells where the target is.
func HostOf(target string) Host {
	if forge.IsGitLab(target) {
		return GitLab
	}
	return GitHub
}

// Prefix of the names of targets in the settings. The user does not enter it.
func (h Host) Prefix() string {
	if h == GitLab {
		return forge.GitLabPrefix
	}
	return ""
}

// EnteredName is the name of a target without the prefix.
func EnteredName(target string) string { return strings.TrimPrefix(target, forge.GitLabPrefix) }

// TargetTexts are the words for targets of a service.
type TargetTexts struct{ Name, Example, Add, Labels, Hint string }

// TargetTexts of the service.
func (h Host) TargetTexts() TargetTexts {
	common := i18n.T("Warm runners are always running and take a job at once. Cold runners start when jobs are queued. At most warm + cold runners work at the same time.")
	if h == GitLab {
		return TargetTexts{i18n.T("Project or group"), i18n.T("group/project or group"), i18n.T("Add a project or a group"), i18n.T("Tags"),
			common + "\n" + i18n.T("A group serves all its projects. “Whole GitLab” adds shared runners for all projects and needs the token of an administrator. Jobs with these tags and jobs without tags are taken. Jobs run in the images from .gitlab-ci.yml. Only the docker engine is supported.")}
	}
	return TargetTexts{i18n.T("Repository"), i18n.T("owner/repo or organization"), i18n.T("Add a repository or an organization"), i18n.T("Labels"),
		common + "\n" + i18n.T("“All my repositories”: cold runners with a common limit. A repository on its own line uses its own settings.")}
}

// NewTarget checks the numbers and splits the labels of an entered target.
func (h Host) NewTarget(name, warm, cold, labels string) (config.Target, error) {
	name = EnteredName(strings.TrimSpace(name))
	t := config.Target{Name: h.Prefix() + name}
	var err1, err2 error
	t.Warm, err1 = strconv.Atoi(strings.TrimSpace(warm))
	t.Cold, err2 = strconv.Atoi(strings.TrimSpace(cold))
	if err1 != nil || err2 != nil {
		return t, i18n.Errorf("%s: the number of runners must be a number", name)
	}
	t.Labels = strings.FieldsFunc(labels, func(c rune) bool { return c == ',' || c == ' ' })
	return t, nil
}

// SignInHelp is shown when the browser cannot be used for signing in.
func SignInHelp() string {
	return i18n.T("Create an OAuth App at github.com/settings/developers, enable Device Flow,\nenter its Client ID in the field below and save the settings.\n\nOr sign in with a token or with gh CLI.")
}
