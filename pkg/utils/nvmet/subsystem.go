package nvmet

import (
	"encoding/json"
	"fmt"
)

type Subsys struct {
	Nqn          string `json:"nqn"`
	Model        string `json:"model"`
	Serial       string `json:"serial"`
	AllowAnyHost bool   `json:"allow_any_host"`
}

func (c Subsys) Validate() error {
	if c.Nqn == "" {
		return fmt.Errorf("nqn is empty")
	}
	return nil
}

func (c Subsys) Json() string {
	encoded, err := json.Marshal(c)
	if err != nil {
		panic(err)
	}
	return string(encoded)
}

// Returns true when subsystems are equivalent.
// Ignores Model and Serial if they are empty in requested.
func CheckSubsystemsEquivalent(requested Subsys, existing Subsys) bool {
	if requested.Nqn != existing.Nqn {
		return false
	}
	if requested.AllowAnyHost != existing.AllowAnyHost {
		return false
	}
	if requested.Model != "" && requested.Model != existing.Model {
		return false
	}
	if requested.Serial != "" && requested.Serial != existing.Serial {
		return false
	}
	return true
}

func (s Snippets) ListSubsys() ([]string, error) {
	path := "/sys/kernel/config/nvmet/subsystems/"
	return s.tr.Cmds().Dir(path).ListFiles(s.ctx)
}

func (s Snippets) ReadSubsys(subsysNqn string) (*Subsys, error) {
	cmds := s.tr.Cmds()

	path := fmt.Sprintf("/sys/kernel/config/nvmet/subsystems/%s", subsysNqn)
	stat, err := s.tr.Cmds().File(path).Stat(s.ctx)
	if err != nil {
		return nil, fmt.Errorf("check if folder '%s' exists: %w", path, err)
	}
	if !stat.ParentExists {
		return nil, fmt.Errorf("folder /sys/kernel/config/nvmet/subsystems does not exist")
	}
	if !stat.FileExists {
		// subsys does not exist in nvmet
		return nil, nil
	}

	attrPath := fmt.Sprintf("%s/attr_model", path)
	model, err := cmds.File(attrPath).ReadString(s.ctx)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", attrPath, err)
	}
	attrPath = fmt.Sprintf("%s/attr_serial", path)
	serial, err := cmds.File(attrPath).ReadString(s.ctx)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", attrPath, err)
	}
	attrPath = fmt.Sprintf("%s/attr_allow_any_host", path)
	allowAnyHostRaw, err := cmds.File(attrPath).ReadString(s.ctx)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", attrPath, err)
	}

	allowAnyHost := false
	if allowAnyHostRaw == "1" {
		allowAnyHost = true
	}

	return &Subsys{
		Nqn:          subsysNqn,
		Model:        model,
		Serial:       serial,
		AllowAnyHost: allowAnyHost,
	}, nil
}

func (s Snippets) ConfigureSubsys(c Subsys) error {
	cmds := s.tr.SudoCmds()

	err := c.Validate()
	if err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	path := fmt.Sprintf("/sys/kernel/config/nvmet/subsystems/%s", c.Nqn)
	err = cmds.Dir(path).Create(s.ctx, false)
	if err != nil {
		return fmt.Errorf("mkdir %s: %w", path, err)
	}
	allowAnyHost := "0"
	if c.AllowAnyHost {
		allowAnyHost = "1"
	}

	attrPath := fmt.Sprintf("%s/attr_allow_any_host", path)
	err = cmds.File(attrPath).WriteDirect(s.ctx, []byte(allowAnyHost))
	if err != nil {
		return fmt.Errorf("write '%s' to %s/attr_allow_any_host: %w", allowAnyHost, path, err)
	}
	if c.Model != "" {
		attrPath = fmt.Sprintf("%s/attr_model", path)
		err = cmds.File(attrPath).WriteDirect(s.ctx, []byte(c.Model))
		if err != nil {
			return fmt.Errorf("write '%s' to %s/attr_model: %w", c.Model, path, err)
		}
	}
	if c.Serial != "" {
		attrPath = fmt.Sprintf("%s/attr_serial", path)
		err = cmds.File(attrPath).WriteDirect(s.ctx, []byte(c.Serial))
		if err != nil {
			return fmt.Errorf("write '%s' to %s/attr_serial: %w", c.Serial, path, err)
		}
	}
	return nil
}

func (s Snippets) DeleteSubsys(subsysNqn string) error {
	path := fmt.Sprintf("/sys/kernel/config/nvmet/subsystems/%s/", subsysNqn)
	err := s.tr.SudoCmds().Dir(path).RemoveSafe(s.ctx)
	if err != nil {
		return fmt.Errorf("rmdir %s: %w", path, err)
	}
	return nil
}
