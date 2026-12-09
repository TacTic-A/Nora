# Backup

This package implements Nora backup export and import.

It exports `.nrbackup` archives and preserves backward compatibility for
importing legacy `.rbbackup` archives (including manifest validation,
SQLite backup/restore, MySQL/MariaDB dump and restore paths, full backup file
roots, and safe archive extraction).

The backup logic is only intended for supported binary installs. HTTP handlers
should use this package rather than shelling out directly.
