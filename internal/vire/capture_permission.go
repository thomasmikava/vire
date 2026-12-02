package vire

import (
	"errors"
	"strings"
)

const (
	captureAsk       = "ask"
	captureAutomatic = "automatic"
)

var errCapturePlanChanged = errors.New("the capture plan changed. Publish and approve the current plan")

func (s repositorySettings) captureMode() string {
	if s.CaptureMode == captureAutomatic {
		return captureAutomatic
	}
	return captureAsk
}

func (h reviewHub) setCaptureMode(root, mode string) error {
	if h.dir == "" {
		return errors.New("Vire could not open the local repository settings")
	}
	return h.updateRepositorySettings(root, func(settings *repositorySettings) {
		settings.CaptureMode = ""
		if mode == captureAutomatic {
			settings.CaptureMode = mode
		}
	})
}

type capturePermission struct {
	capturePlan
	CanRemember bool     `json:"canRemember,omitempty"`
	AskReasons  []string `json:"askReasons,omitempty"`
}

func (h reviewHub) capturePermission(s store, plan capturePlan, includeOptions bool) capturePermission {
	result := capturePermission{capturePlan: plan}
	result.Approved = false
	if plan.ID == "" {
		return result
	}
	config, local, err := verifiedCaptureConfig(s, plan)
	if err != nil {
		return result
	}
	if approved(s, plan.ID) {
		result.Approved = true
		return result
	}
	if h.dir == "" {
		return result
	}
	settings, err := h.readRepositorySettings(repositoryID(s.repo.root))
	if err != nil {
		return result
	}
	automatic := settings.captureMode() == captureAutomatic
	if !automatic && !includeOptions {
		return result
	}
	result.AskReasons = captureAskReasons(s.repo, config, local)
	if len(result.AskReasons) == 0 {
		result.Approved = automatic
		result.CanRemember = includeOptions && !automatic
	}
	return result
}

func verifiedCaptureConfig(s store, p capturePlan) (Config, LocalConfig, error) {
	config, local, hash, err := configs(s.repo)
	if err != nil {
		return config, local, err
	}
	config, hash, err = applyCaptureSetup(config, hash, p.Setup)
	if err == nil && hash != p.ConfigHash {
		err = errCapturePlanChanged
	}
	return config, local, err
}

func captureAskReasons(repo repository, config Config, local LocalConfig) []string {
	var reasons []string
	if local.Database != "isolated" {
		reasons = append(reasons, "a copy of your test database")
	}
	if len(local.Services) > 0 {
		reasons = append(reasons, "outside services")
	}
	if len(config.PassEnv) > 0 {
		reasons = append(reasons, "environment variables from your computer")
	}
	for _, mode := range local.Accounts {
		if mode == "create" {
			reasons = append(reasons, "test account creation")
			break
		}
	}
	// Both Git worktree and Git archive can run filters before Docker starts.
	keys, err := repo.git("config", "--null", "--name-only", "--list")
	if err != nil {
		return append(reasons, "Git checkout settings Vire could not verify")
	}
	for key := range strings.SplitSeq(string(keys), "\x00") {
		if strings.HasPrefix(key, "filter.") && (strings.HasSuffix(key, ".smudge") || strings.HasSuffix(key, ".process")) {
			reasons = append(reasons, "Git filters that can run outside the sandbox")
			break
		}
	}
	return reasons
}
