package vars

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
)

// EnvVariables is the chosen environment's variables, each value as the JSON it was written as
// (`-V`/`-P` values become JSON strings).
type (
	EnvVariables map[string]json.RawMessage
	EnvMap       map[string]EnvVariables
)

// EnvOptions are the command line's environment flags.
type EnvOptions struct {
	Dir         string            // searched for http-client.env.json and http-client.private.env.json when neither file is given
	Public      string            // -v
	Private     string            // -p
	PublicVars  map[string]string // -V
	PrivateVars map[string]string // -P
}

type ErrIgnored struct {
	error
}

func (i ErrIgnored) Error() string {
	return fmt.Sprintf("ignored error: %s", i.error.Error())
}

var (
	ErrPubFileNotFound     = errors.New("public env file cannot be found")
	ErrPrivateFileNotFound = errors.New("private env file cannot be found")

	PublicFileDefaultName  = "http-client.env.json"
	PrivateFileDefaultName = "http-client.private.env.json"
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
			if err, ok := errors.AsType[ErrIgnored](err); !ok {
				return nil, err
			}
		}
	}

	return em, nil
}

func WithFiles(em EnvMap, public, private string) Option {
	return func(em EnvMap) error {
		var shouldIgnoreErr bool
		if public == "" && private == "" {
			wd, err := os.Getwd()
			if err != nil {
				return err
			}

			public = filepath.Join(wd, PublicFileDefaultName)
			private = filepath.Join(wd, PrivateFileDefaultName)
			shouldIgnoreErr = true
		}

		errPub := LoadAndMerge(em, public)
		errPriv := LoadAndMerge(em, private)

		if errPub == nil && errPriv == nil {
			return nil
		}

		var err error
		switch {
		case errors.Is(errPub, os.ErrNotExist) && errors.Is(errPriv, os.ErrNotExist):
			err = fmt.Errorf("no environment file found: %s, %s", public, private)
		case errPub != nil && errPriv != nil:
			err = errors.Join(errPub, errPriv)
		case errPub != nil:
			if errors.Is(errPub, os.ErrNotExist) {
				err = ErrPubFileNotFound
				break
			}

			err = fmt.Errorf("error when loading public env file: %w", errPub)
		case errPriv != nil:
			if errors.Is(errPriv, os.ErrNotExist) {
				err = ErrPrivateFileNotFound
				break
			}

			err = fmt.Errorf("error when loading private env file: %w", errPriv)
		}

		if shouldIgnoreErr {
			return ErrIgnored{error: err}
		}

		return err
	}
}

func WithVars(envMap EnvMap, vars EnvVariables) Option {
	return func(em EnvMap) error {
		for _, varsByEnv := range envMap {
			maps.Copy(varsByEnv, vars)
		}

		return nil
	}
}

func WithVarsByEnv(envMap EnvMap, vars EnvMap) Option {
	return func(em EnvMap) error {
		for env, varsByEnv := range envMap {
			if vars[env] == nil {
				continue
			}
			maps.Copy(varsByEnv, vars[env])
		}

		return nil
	}
}

// apparently into does not need to be a pointer
func LoadAndMerge(into EnvMap, path string) error {
	src, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	pathEnvMap := EnvMap{}
	err = json.Unmarshal(src, pathEnvMap)
	if err != nil {
		return err
	}

	for env, envVariables := range pathEnvMap {
		maps.Copy(pathEnvMap[env], envVariables)
	}

	return nil
}
