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

var (
	ErrPubFileNotFound     = errors.New("public env file cannot be found")
	ErrPrivateFileNotFound = errors.New("private env file cannot be found")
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

func LoadEnvFiles(o EnvOptions) (EnvMap, error) {
	pub, priv := o.Public, o.Private
	if pub == "" && priv == "" {
		pub = filepath.Join(o.Dir, "http-client.env.json")
		priv = filepath.Join(o.Dir, "http-client.private.env.json")
	}

	rootEnvMap := EnvMap{}
	errPub := LoadAndMergeFile(rootEnvMap, pub)
	errPriv := LoadAndMergeFile(rootEnvMap, priv)

	switch {
	case errors.Is(errPub, os.ErrNotExist) && errors.Is(errPriv, os.ErrNotExist):
		return nil, fmt.Errorf("no environment file found: %s, %s", pub, priv)
	case errPub != nil && errPriv != nil:
		return nil, errors.Join(errPub, errPriv)
	case errPub != nil:
		if errors.Is(errPub, os.ErrNotExist) {
			return rootEnvMap, ErrPubFileNotFound
		}

		return rootEnvMap, fmt.Errorf("error when loading public env file: %w", errPub)
	case errPriv != nil:
		if errors.Is(errPriv, os.ErrNotExist) {
			return rootEnvMap, ErrPrivateFileNotFound
		}

		return rootEnvMap, fmt.Errorf("error when loading private env file: %w", errPriv)
	}

	return rootEnvMap, nil
}

// apparently into does not need to be a pointer
func LoadAndMergeFile(into EnvMap, path string) error {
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
