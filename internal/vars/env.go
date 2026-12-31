package vars

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
)

// EnvVariables is the chosen environment's variables, each value as the JSON it was written as
// (`-V` values become JSON strings).
type (
	EnvVariables map[string]json.RawMessage
	EnvMap       map[string]EnvVariables
)

type ErrIgnored struct {
	error
}

func (i ErrIgnored) Error() string {
	return fmt.Sprintf("ignored error: %s", i.error.Error())
}

var (
	ErrPubFileNotFound     = errors.New("public env file cannot be found")
	ErrPrivateFileNotFound = errors.New("private env file cannot be found")

	PublicFileName  = "http-client.env.json"
	PrivateFileName = "http-client.private.env.json"
)

func UseEnv(envMap EnvMap, env string) (EnvVariables, error) {
	if env == "" {
		return nil, fmt.Errorf("pick an environment with -e: %s", slices.Collect(maps.Keys(envMap)))
	}

	envVariables, ok := envMap[env]
	if !ok {
		return nil, fmt.Errorf("no environment named %s (available: %s)", env, slices.Collect(maps.Keys(envMap)))
	}

	return envVariables, nil
}

type Option func(EnvMap) error

func NewEnv(options ...Option) (EnvMap, error) {
	em := EnvMap{}
	for _, o := range options {
		err := o(em)
		if err != nil {
			if _, ok := errors.AsType[ErrIgnored](err); !ok {
				return nil, err
			}
		}
	}

	return em, nil
}

func WithFile(filepath string, shouldIgnoreErrors bool) Option {
	return func(em EnvMap) error {
		err := LoadAndMerge(em, filepath)
		if err != nil {
			if shouldIgnoreErrors {
				return ErrIgnored{error: err}
			}
			return err
		}

		return nil
	}
}

func WithVars(vars EnvVariables) Option {
	return func(em EnvMap) error {
		for _, varsByEnv := range em {
			maps.Copy(varsByEnv, vars)
		}

		return nil
	}
}

// apparently into does not need to be a pointer
func LoadAndMerge(into EnvMap, path string) error {
	if into == nil {
		return errors.New("LoadAndMerge: 'into' is nil")
	}

	if path == "" {
		return errors.New("LoadAndMerge: 'path' is empty")
	}

	src, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	pathEnvMap := EnvMap{}
	err = json.Unmarshal(src, &pathEnvMap)
	if err != nil {
		return err
	}

	for env, envVariables := range pathEnvMap {
		if into[env] == nil {
			into[env] = EnvVariables{}
		}
		maps.Copy(into[env], envVariables)
	}

	return nil
}
