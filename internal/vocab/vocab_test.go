package vocab_test

import (
	"testing"

	"github.com/dv-proj/ailter/internal/vocab"
)

func TestSpelling(t *testing.T) {
	if got := vocab.FlagConfig.Arg(); got != "-config" {
		t.Errorf("Arg() = %q", got)
	}
	if got := vocab.SettingMode.Usage("run mode"); got != "run mode (env AILTER_MODE)" {
		t.Errorf("Usage() = %q", got)
	}
}

func TestSettingsAreDistinct(t *testing.T) {
	flags, envs := map[vocab.Flag]bool{}, map[vocab.Env]bool{}
	for _, s := range []vocab.Setting{vocab.SettingConfig, vocab.SettingListen, vocab.SettingStatusListen, vocab.SettingUpstream, vocab.SettingMode, vocab.SettingLogLevel} {
		if flags[s.Flag] || envs[s.Env] {
			t.Errorf("duplicate setting %+v", s)
		}
		flags[s.Flag], envs[s.Env] = true, true
	}
}
