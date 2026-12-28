package command

import (
	"html/template"
	"strings"
	"unicode"

	"github.com/drone/funcmap"
	"github.com/gexec/gexec/pkg/version"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

const (
	defaultServerAddress = "http://localhost:8080"
)

var (
	rootCmd = &cobra.Command{
		Use:           "gexec-client",
		Short:         "Generic execution platform for Ansible/OpenTofu/Terraform",
		SilenceErrors: false,
		SilenceUsage:  true,

		Version: strings.Join(
			[]string{
				version.String,
				version.Revision,
			},
			"@",
		),

		CompletionOptions: cobra.CompletionOptions{
			DisableDefaultCmd: true,
		},
	}

	// basicFuncMap provides template helpers provided by library.
	basicFuncMap = funcmap.Funcs

	// globalFuncMap provides global template helper functions.
	globalFuncMap = template.FuncMap{
		"camelize": func(s string) (string, error) {
			parts := strings.Split(s, "_")

			for i, part := range parts {
				if len(part) > 0 {
					runes := []rune(part)
					runes[0] = unicode.ToUpper(runes[0])
					parts[i] = string(runes)
				}
			}

			return strings.Join(parts, ""), nil
		},
	}
)

func init() {
	cobra.OnInitialize(setupConfig)

	rootCmd.PersistentFlags().BoolP("help", "h", false, "Show the help, so what you see now")
	rootCmd.PersistentFlags().BoolP("version", "v", false, "Print the current version of that tool")

	rootCmd.PersistentFlags().String("server-address", defaultServerAddress, "Server address")
	_ = viper.BindPFlag("server.address", rootCmd.PersistentFlags().Lookup("server-address"))

	rootCmd.PersistentFlags().String("server-token", "", "Server token")
	_ = viper.BindPFlag("server.token", rootCmd.PersistentFlags().Lookup("server-token"))

	rootCmd.PersistentFlags().String("client-token", "", "Access token (gxt_...) of a user or service account, also GEXEC_CLIENT_TOKEN")
	_ = viper.BindPFlag("client.token", rootCmd.PersistentFlags().Lookup("client-token"))

	rootCmd.PersistentFlags().String("server-username", "", "Server username")
	_ = viper.BindPFlag("server.username", rootCmd.PersistentFlags().Lookup("server-username"))

	rootCmd.PersistentFlags().String("server-password", "", "Server password")
	_ = viper.BindPFlag("server.password", rootCmd.PersistentFlags().Lookup("server-password"))
}

// Run parses the command line arguments and executes the program.
func Run() error {
	return rootCmd.Execute()
}
