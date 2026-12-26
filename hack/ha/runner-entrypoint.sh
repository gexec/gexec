#!/bin/sh
set -e

apk add --no-cache git ca-certificates >/dev/null

# The repository the demo project is pointed to, so no network is needed.
if [ ! -d /srv/repo.git ]; then
  git config --global user.email ha@localhost
  git config --global user.name ha
  git config --global init.defaultBranch master
  git config --global --add safe.directory '*'

  git init -q /tmp/repo
  mkdir -p /tmp/repo/ansible
  printf -- '- hosts: all\n  tasks: []\n' >/tmp/repo/ansible/ping.yml
  printf '[all]\nlocalhost\n' >/tmp/repo/inventory.ini
  git -C /tmp/repo add -A
  git -C /tmp/repo commit -q -m init
  git clone -q --bare /tmp/repo /srv/repo.git
fi

exec /usr/bin/gexec-runner start
