#!/bin/sh
set -e

redis-cli SET system_cache:missed_updates 0 NX
redis-cli SET system_cache:external_api:updated_at "1970-01-01 03:00:00" NX
redis-cli SET system_cache:external_api:value "{}" NX