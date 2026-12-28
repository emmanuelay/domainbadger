package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/emmanuelay/domainbadger/internal/app"
	"github.com/emmanuelay/domainbadger/internal/config"
	"github.com/spf13/cobra"
)

var (
	// Version information (set at build time)
	version = "dev"
	commit  = "none"
	date    = "unknown"

	// Configuration flags
	allCharacters bool
	alpha         bool
	alphaNumeric  bool
	numeric       bool
	customRange   string
	delay         int64
	tlds          string
	maxLookups    int
	details       bool
	forSale       bool
	proxyURL      string
	proxyFile     string
	proxyDownload bool
)

// rootCmd represents the base command when called without any subcommands
var rootCmd = &cobra.Command{
	Use:   "domainbadger [flags] <searchterms>",
	Short: "Find unregistered domains using wildcards & character combinations",
	Long: `Domainbadger is a fast and simple CLI tool used to find unregistered domains
using wildcards & characterset combinations.

Underscore (_) is treated as the wildcard character and is replaced with
different combinations of the selected character set.

Example:
  domainbadger --custom aoe --tld se,net,nu h_ll_ w_rld d_min_ti_n

This will perform WHOIS or RDAP lookups on domain combinations using the characters
'aoe' in the search terms 'h_ll_', 'w_rld', and 'd_min_ti_n' with the TLDs
'se', 'net', and 'nu'.`,
	Example: `  # Search with custom characters
  domainbadger -c aoe -t se,net h_ll_ w_rld
  domainbadger --custom aoe --tld se,net h_ll_ w_rld

  # Search with alphabetic characters
  domainbadger -a -t com,net c_t d_g

  # Search with alphanumeric characters
  domainbadger -n -t net t_st

  # Search with numeric characters
  domainbadger -N -t com ap_ _pp

  # Only show domains that are available or for sale
  domainbadger --for-sale -a -t com,nl ex_mple

  # Send all lookups through a proxy
  domainbadger --proxy socks5://127.0.0.1:1080 -a -t com ex_mple

  # Send each lookup through a random proxy, from a file or a public list
  domainbadger --proxy-file proxies.txt -a -t com ex_mple
  domainbadger --proxy-download -a -t com ex_mple`,
	Args: func(cmd *cobra.Command, args []string) error {
		// Allow no args if only showing version
		versionFlag, _ := cmd.Flags().GetBool("version")
		if versionFlag {
			return nil
		}
		return cobra.MinimumNArgs(1)(cmd, args)
	},
	RunE: runDomainCheck,

	// Errors are printed by main
	SilenceErrors: true,
	SilenceUsage:  true,
}

// Execute adds all child commands to the root command and sets flags appropriately.
func Execute(ver, cmt, dt string) error {
	version = ver
	commit = cmt
	date = dt
	return rootCmd.Execute()
}

func init() {
	// Character set flags (mutually exclusive - if any specific flag is set, disable "all")
	rootCmd.Flags().BoolVarP(&alpha, "alpha", "a", false, "Use alphabetic range (a-z)")
	rootCmd.Flags().BoolVarP(&alphaNumeric, "alphanum", "n", false, "Use alphanumeric range (a-z, 0-9)")
	rootCmd.Flags().BoolVarP(&numeric, "numeric", "N", false, "Use numeric range (0-9)")
	rootCmd.Flags().BoolVarP(&allCharacters, "all", "A", false, "Use all possible characters (a-z, 0-9, -), used if no other range is selected")
	rootCmd.Flags().StringVarP(&customRange, "custom", "c", "", "Use a custom character range (ex. abc123)")

	// Lookup configuration flags
	rootCmd.Flags().Int64VarP(&delay, "delay", "d", 500, "Delay between lookups to the same server, in milliseconds")
	rootCmd.Flags().StringVarP(&tlds, "tld", "t", "com", "TLDs to search. Use comma to add multiple (ex. com,org,net)")
	rootCmd.Flags().IntVarP(&maxLookups, "max", "m", 100000, "Maximum number of combinations allowed in a search, 0 for no limit")

	rootCmd.Flags().BoolVar(&details, "details", false, "Get expiry date and registrant for all registered domains (slower)")

	rootCmd.Flags().BoolVar(&forSale, "for-sale", false, "Only show domains that are available or for sale")

	rootCmd.Flags().StringVar(&proxyURL, "proxy", "", "Send lookups through a proxy (ex. socks5://127.0.0.1:1080), slower since DNS is not used")
	rootCmd.Flags().StringVar(&proxyFile, "proxy-file", "", "Send each lookup through a random proxy from a file, one per line")
	rootCmd.Flags().BoolVar(&proxyDownload, "proxy-download", false, "Download a list of public proxies, and send each lookup through a random one (slower)")

	// Version flag
	rootCmd.Flags().BoolP("version", "v", false, "Show version information")
}

func runDomainCheck(cmd *cobra.Command, args []string) error {
	// Handle version flag
	versionFlag, _ := cmd.Flags().GetBool("version")
	if versionFlag {
		fmt.Printf("domainbadger version %s\ncommit: %s\nbuilt: %s\n", version, commit, date)
		return nil
	}

	// Build configuration from flags
	cfg := config.Configuration{
		AllCharacters:  allCharacters,
		Alpha:          alpha,
		AlphaNumeric:   alphaNumeric,
		Numeric:        numeric,
		CustomRange:    customRange,
		Delay:          delay,
		MaxLookups:     maxLookups,
		Details:        details,
		ForSale:        forSale,
		Proxy:          proxyURL,
		ProxyFile:      proxyFile,
		ProxyDownload:  proxyDownload,
		TLD:            config.ParseTLDs(tlds),
		SearchPatterns: args,
	}

	// Validate configuration
	if err := config.ValidateConfiguration(cfg); err != nil {
		return fmt.Errorf("configuration error: %w", err)
	}

	// Stop on Ctrl-C and print the results so far. A second Ctrl-C exits immediately.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	context.AfterFunc(ctx, stop)

	return app.Run(ctx, cfg)
}
