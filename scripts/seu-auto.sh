#!/bin/sh
# Older automation may still use this path. Never read passwords or retry a failed login.
set -eu
exec "${SEU_CLI:-seu-cli}" "$@"
