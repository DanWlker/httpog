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

var (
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
			return nil, err
		}
	}

	return em, nil
}

// WithFile reads an env file into the map. When optional (a file looked for, not given with
// -v/-p), a missing file is skipped; any other error, such as bad JSON, is still returned.
func WithFile(filepath string, optional bool) Option {
	return func(em EnvMap) error {
		if em == nil {
			return errors.New("WithFile: 'em' is nil")
		}

		if filepath == "" {
			return errors.New("WithFile: 'filepath' is empty")
		}

		src, err := os.ReadFile(filepath)
		if err != nil {
			if optional && errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}

		pathEnvMap := EnvMap{}
		err = json.Unmarshal(src, &pathEnvMap)
		if err != nil {
			return fmt.Errorf("%s: %w", filepath, err)
		}

		for env, envVariables := range pathEnvMap {
			if envVariables == nil { // `"dev": null` unmarshals without an error
				return fmt.Errorf("%s: environment %q must be a JSON object", filepath, env)
			}
			if em[env] == nil {
				em[env] = EnvVariables{}
			}
			maps.Copy(em[env], envVariables)
		}

		return nil
	}
}

func WithVars(vars EnvVariables) Option {
	return func(em EnvMap) error {
		if em == nil {
			return errors.New("WithVars: 'em' is nil")
		}

		for _, varsByEnv := range em {
			maps.Copy(varsByEnv, vars)
		}

		return nil
	}
}
