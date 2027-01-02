# Security policy

## Supported versions

Only the latest version is supported.
Please ensure that you're always using the latest release.

Binaries and Docker images of the latest release are rebuilt daily using the latest versions of dependencies.
See the [release and support policy](docs/releases.md) for details.

If you compile FrankenPHP yourself, use the latest patch release of a [PHP version supported by the PHP project](https://www.php.net/supported-versions.php).
Other PHP versions are not supported.

## Security model

FrankenPHP embeds the PHP interpreter into a Go and Caddy server, so its trust boundaries span Go, C, and PHP.
Before auditing the project or reporting an issue, read the [security model documentation](docs/security.md),
which describes what is trusted, what is not, and which attack surfaces belong to FrankenPHP itself.

## Reporting a vulnerability

If you believe you have discovered a security issue directly affecting FrankenPHP,
please do **NOT** report it publicly.

Please write a detailed vulnerability report and send it [through GitHub](https://github.com/php/frankenphp/security/advisories/new) or to [kevin+frankenphp-security@dunglas.dev](mailto:kevin+frankenphp-security@dunglas.dev?subject=Security%20issue%20affecting%20FrankenPHP).

Only vulnerabilities directly affecting FrankenPHP should be reported to this project.
Flaws affecting components used by FrankenPHP (PHP, Caddy, Go...) or using FrankenPHP (Laravel Octane, PHP Runtime...) should be reported to the relevant projects.
