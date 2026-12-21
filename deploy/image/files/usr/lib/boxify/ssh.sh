#!/bin/bash
# SSH login for developers from ssh_key/ssh_user in boxify.txt on the boot
# partition. Runs on every start: on the read-only system the user, key and
# SSH setup live in RAM and are recreated each time, so the key can be added
# or removed at any time by editing boxify.txt on any computer.
# (Raspberry Pi Imager offers no settings like user or SSH for own images.)
set -uo pipefail
CFG=/boot/firmware/boxify.txt
get() { [ -f "$CFG" ] || return 0; sed -n "s/^[[:space:]]*$1[[:space:]]*=[[:space:]]*//p" "$CFG" | tail -1 | tr -d '\r' | sed 's/[[:space:]]*$//'; }
SSH_KEY="$(get ssh_key)"
SSH_USER="$(get ssh_user)"; SSH_USER="${SSH_USER:-pi}"
[ -n "$SSH_KEY" ] || exit 0

if ! [[ "$SSH_USER" =~ ^[a-z][a-z0-9-]{0,31}$ ]]; then
  echo "invalid ssh_user '$SSH_USER', SSH not set up"; exit 1
fi
if ! [[ "$SSH_KEY" =~ ^(ssh-(ed25519|rsa)|ecdsa-sha2-nistp(256|384|521)|sk-[a-z0-9@.-]+)\ [A-Za-z0-9+/=]+ ]]; then
  echo "ssh_key does not look like a public key, SSH not set up"; exit 1
fi
groups=""
for g in adm audio video input netdev sudo; do getent group "$g" >/dev/null && groups="$groups${groups:+,}$g"; done
if id "$SSH_USER" >/dev/null 2>&1; then
  # Raspberry Pi OS ships "pi" with no login shell until Imager configures it
  usermod -s /bin/bash -aG "$groups" "$SSH_USER"
  [ -d "$(getent passwd "$SSH_USER" | cut -d: -f6)" ] || mkhomedir_helper "$SSH_USER" 2>/dev/null || install -d -m 755 -o "$SSH_USER" -g "$SSH_USER" "$(getent passwd "$SSH_USER" | cut -d: -f6)"
else
  useradd -m -s /bin/bash -G "$groups" "$SSH_USER"
fi
echo "$SSH_USER ALL=(ALL) NOPASSWD:ALL" > "/etc/sudoers.d/010_boxify-$SSH_USER"
chmod 440 "/etc/sudoers.d/010_boxify-$SSH_USER"
home="$(getent passwd "$SSH_USER" | cut -d: -f6)"
install -d -m 700 -o "$SSH_USER" -g "$SSH_USER" "$home/.ssh"
printf '%s\n' "$SSH_KEY" > "$home/.ssh/authorized_keys" # only the key from boxify.txt
chown "$SSH_USER:$SSH_USER" "$home/.ssh/authorized_keys"; chmod 600 "$home/.ssh/authorized_keys"
printf 'PasswordAuthentication no\nKbdInteractiveAuthentication no\n' > /etc/ssh/sshd_config.d/10-boxify.conf # keys only
rm -f /etc/ssh/sshd_config.d/rename_user.conf # Raspberry Pi OS banner "SSH may not work until a valid user …"
systemctl restart ssh.service
echo "SSH enabled for $SSH_USER (key login only)"
