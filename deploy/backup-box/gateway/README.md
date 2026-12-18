Put one file here (gitignored):

- `rclone.conf`: the remote named in `GATEWAY_REMOTE`. Its key should not be able to delete:
  agents can only append, and with bucket versioning on, a hacked gateway cannot destroy the
  storage copy. (restic's append-only REST mode still needs to write and delete under `locks/`.)

The logins are not here: the worker writes them into the `gateway-auth` volume, one per agent,
and the gateway reads it read-only.
