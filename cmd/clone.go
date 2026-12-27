package cmd

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/abiosoft/colima/cli"
	"github.com/abiosoft/colima/cmd/root"
	"github.com/abiosoft/colima/config"
	"github.com/abiosoft/colima/config/configmanager"
	"github.com/abiosoft/colima/environment/vm/lima/limautil"
	"github.com/abiosoft/colima/util"
	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
)

// cloneCmd represents the clone command
var cloneCmd = &cobra.Command{
	Use:   "clone <profile> <new-profile>",
	Short: "clone Colima profile",
	Long:  `Clone the Colima profile.`,
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		from := config.ProfileFromName(args[0])
		to := config.ProfileFromName(args[1])

		logrus.Infof("preparing to clone %s...", from.DisplayName)

		// verify source profile exists
		if stat, err := os.Stat(from.LimaInstanceDir()); err != nil || !stat.IsDir() {
			return fmt.Errorf("colima profile '%s' does not exist", from.ShortName)
		}

		// verify destination profile does not exist
		for _, dir := range []string{to.LimaInstanceDir(), limautil.DiskDir(to.ID)} {
			if _, err := os.Stat(dir); err == nil {
				return fmt.Errorf("colima profile '%s' already exists, delete with `colima delete --data %s` and try again", to.ShortName, to.ShortName)
			}
		}

		// disks of a running VM cannot be copied consistently
		instances, err := limautil.RunningInstances()
		if err != nil {
			return fmt.Errorf("error verifying that %s is stopped: %w", from.DisplayName, err)
		}
		for _, i := range instances {
			if i.Name == from.ShortName {
				return fmt.Errorf("%s is running, stop with `colima stop %s` and try again", from.DisplayName, from.ShortName)
			}
		}

		if err := cloneProfile(from, to); err != nil {
			// do not leave a partial profile behind
			_ = os.RemoveAll(to.LimaInstanceDir())
			_ = os.RemoveAll(limautil.DiskDir(to.ID))
			_ = os.Remove(to.StoreFile())
			_ = os.Remove(to.File())
			return err
		}

		logrus.Info("clone successful")
		logrus.Infof("run `colima start %s` to start the newly cloned profile", to.ShortName)
		return nil
	},
}

func cloneProfile(from, to *config.Profile) error {
	logrus.Info("cloning virtual machine...")
	if err := cloneDir(from.LimaInstanceDir(), to.LimaInstanceDir()); err != nil {
		return fmt.Errorf("error copying VM: %w", err)
	}

	// container data
	if _, err := os.Stat(limautil.DiskDir(from.ID)); err == nil {
		logrus.Info("cloning container data...")
		if err := cloneDir(limautil.DiskDir(from.ID), limautil.DiskDir(to.ID)); err != nil {
			return fmt.Errorf("error copying container data: %w", err)
		}
	}
	if _, err := os.Stat(from.StoreFile()); err == nil {
		if err := cloneFile(from.StoreFile(), to.StoreFile()); err != nil {
			return fmt.Errorf("error copying settings: %w", err)
		}
	}

	logrus.Info("copying config...")
	for src, dest := range map[string]string{
		from.File():      to.File(),
		from.StateFile(): to.StateFile(),
	} {
		if _, err := os.Stat(src); err != nil {
			// not present if the config was not saved
			continue
		}
		conf, err := configmanager.LoadFrom(src)
		if err != nil {
			return fmt.Errorf("error reading config: %w", err)
		}
		// the default hostname is derived from the profile
		if conf.Hostname == from.ID {
			conf.Hostname = to.ID
		}
		// the port cannot be shared by both profiles
		conf.SSHPort = 0
		if err := configmanager.SaveToFile(conf, dest); err != nil {
			return fmt.Errorf("error copying config: %w", err)
		}
	}
	return nil
}

// cloneDir copies the content of an instance or disk directory,
// excluding the files that are specific to a running instance.
func cloneDir(src, dest string) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dest, 0700); err != nil {
		return err
	}

	for _, entry := range entries {
		name := entry.Name()
		srcFile, destFile := filepath.Join(src, name), filepath.Join(dest, name)

		switch filepath.Ext(name) {
		case ".pid", ".sock", ".tmp", ".log":
			continue
		}

		switch {
		case name == "in_use_by", name == "protected":
			continue
		case name == "vz-identifier":
			// must be unique to each VM, Lima generates a new one if empty.
			if err := os.WriteFile(destFile, nil, 0644); err != nil {
				return err
			}
		case entry.Type()&os.ModeSymlink != 0:
			// Lima links between the disk files in the directory
			target, err := os.Readlink(srcFile)
			if err != nil {
				return err
			}
			if rel, err := filepath.Rel(src, target); err == nil && filepath.IsAbs(target) && filepath.IsLocal(rel) {
				target = filepath.Join(dest, rel)
			}
			if err := os.Symlink(target, destFile); err != nil {
				return err
			}
		case entry.Type().IsRegular():
			if err := cloneFile(srcFile, destFile); err != nil {
				return err
			}
		}
	}
	return nil
}

// cloneFile copies a file with copy-on-write, if supported by the filesystem.
func cloneFile(src, dest string) error {
	args := []string{"--reflink=auto", "--sparse=always"}
	if util.MacOS() {
		args = []string{"-c"}
	}
	cmd := cli.Command("cp", append(args, src, dest)...)
	cmd.Stderr = nil
	if cmd.Run() == nil {
		return nil
	}
	return cli.Command("cp", src, dest).Run()
}

func init() {
	root.Cmd().AddCommand(cloneCmd)
	cloneCmd.Hidden = true

}
