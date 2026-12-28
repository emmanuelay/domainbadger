# Domainbadger

Domainbadger is a fast and simple CLI-tool used to find unregistered domains using wildcards & characterset combinations.

## Installation

### Homebrew

```sh
brew install emmanuelay/tap/domainbadger
```

### Go

```sh
go install github.com/emmanuelay/domainbadger@latest
```

## Demo

[![asciicast](https://asciinema.org/a/525969.svg)](https://asciinema.org/a/525969)

**Example**
```sh
domainbadger -c aoe -t se,net,nu h_ll_ w_rld d_min_ti_n
```

This will perform a lookup on domain name combinations using selected top-level domains (`se`, `net`, and `nu`) and combinations of the characters `aoe` in three separate search terms `h_ll_`, `w_rld`, and `d_min_ti_n`. Underscore `_` is treated as the wildcard character and is replaced with different combinations of `aoe`.

`h_ll_` contains two wildcard characters, which means domainbadger will combine `aoe` in all possible combinations using 2 character slots (3 characters in 2 slots can be combined in 3^2 = 9 possible combinations: `halla`, `hallo`, `halle`, etc.).

## Usage
```
domainbadger [flags] <searchterms>

Flags:
  -A, --all             Use all possible characters (a-z, 0-9, -), used if no other range is selected
  -a, --alpha           Use alphabetic range (a-z)
  -n, --alphanum        Use alphanumeric range (a-z, 0-9)
  -c, --custom string   Use a custom character range (ex. abc123)
  -d, --delay int       Delay between lookups to the same server, in milliseconds (default 500)
      --details         Get expiry date and registrant for all registered domains (slower)
      --for-sale        Only show domains that are available or for sale
  -h, --help            Help for domainbadger
  -m, --max int         Maximum number of combinations allowed in a search, 0 for no limit (default 100000)
  -N, --numeric         Use numeric range (0-9)
      --proxy string    Send lookups through a proxy (ex. socks5://127.0.0.1:1080), slower since DNS is not used
  -t, --tld string      TLDs to search. Use comma to add multiple (ex. com,org,net) (default "com")
  -v, --version         Show version information
```

Domains with name servers in DNS are registered, so the registry is only asked about the others. This makes searches much faster, but leaves out the expiry date and registrant. Use `--details` to ask the registry about every domain.

Registries are asked using WHOIS. RDAP is used for TLDs without a WHOIS server (ex. `io`, `dev` and `app`), or when the WHOIS server doesn't give a usable answer. If a server throttles you, domainbadger pauses, slows down and tries again. Lookups that still fail are marked with ❌, which means that it's unknown whether the domain is registered.

Registered domains are also checked for a `_for-sale` marker in DNS ([RFC 10023](https://www.rfc-editor.org/info/rfc10023)). If there is one, the `for sale` column shows the asking price and contact link, or `yes` if the holder hasn't published any details. This is written by the domain holder, so be careful with links and treat prices as indicative.

Use `--for-sale` to only show domains that are available or for sale. Failed lookups are still shown, since those domains may be available.

Use `--proxy` to send all lookups through a proxy. It takes `socks5://`, `http://` and `https://` URLs, with an optional `user:password@` before the host. If the proxy fails, so do the lookups; they never connect directly instead. WHOIS uses port 43, which many HTTP proxies refuse, so SOCKS is the safer choice.

DNS queries can't go through the proxy, so none are made. The registry is asked about every domain, as with `--details`, the `for sale` column shows `unknown` for registered domains, and `--for-sale` can't be used.

Press Ctrl-C to stop a search and print the results so far.

### Examples
```sh
# Search with custom characters
domainbadger -c aoe -t se,net h_ll_ w_rld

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

# Show version
domainbadger -v
```
