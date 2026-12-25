#!/usr/bin/env bash
# Written in [Amber](https://amber-lang.com/)
# version: 0.6.0-alpha
# Regenerate with Amber 0.6.0-alpha:
# amber build --target bash-3.2 --no-proc bshchk install.ab install.sh && sed -i 's/[[:blank:]]*$//' install.sh
# install_oir()
install_oir__0_v0() {
    local command_0
    command_0="$(uname -s)"
    __status=$?
    if [ "${__status}" != 0 ]; then
        ret_install_oir0_v0=''
        return "${__status}"
    fi
    local os_11="${command_0}"
    local command_1
    command_1="$(uname -m)"
    __status=$?
    if [ "${__status}" != 0 ]; then
        ret_install_oir0_v0=''
        return "${__status}"
    fi
    local machine_12="${command_1}"
    local arch_13=""
    if [ "$(( $([ "_${os_11}" != "_Linux" ]; echo $?) && $([ "_${machine_12}" != "_x86_64" ]; echo $?) ))" != 0 ]; then
        arch_13="amd64"
    elif [ "$(( $([ "_${os_11}" != "_Linux" ]; echo $?) && $([ "_${machine_12}" != "_aarch64" ]; echo $?) ))" != 0 ]; then
        arch_13="arm64"
    else
        local error_14="Unsupported platform: ${os_11}/${machine_12} (expected Linux AMD64 or ARM64)."
        printf '%s
' "${error_14}" >&2
        __status=$?
        ret_install_oir0_v0=''
        return 1
    fi
    test -n "$HOME"
    __status=$?
    if [ "${__status}" != 0 ]; then
        printf '%s
' 'HOME must be set.' >&2
        __status=$?
        ret_install_oir0_v0=''
        return 1
    fi
    local command_2
    command_2="$(printf '%s' "$HOME/.local/bin")"
    __status=$?
    if [ "${__status}" != 0 ]; then
        ret_install_oir0_v0=''
        return "${__status}"
    fi
    local bin_dir_15="${command_2}"
    local dest_16="${bin_dir_15}/oir"
    test ! -e "${dest_16}" && test ! -L "${dest_16}"
    __status=$?
    if [ "${__status}" != 0 ]; then
        local error_17="${dest_16} already exists. To update an existing oir install, run: oir self up"
        printf '%s
' "${error_17}" >&2
        __status=$?
        ret_install_oir0_v0=''
        return 1
    fi
    mkdir -p -- "${bin_dir_15}"
    __status=$?
    if [ "${__status}" != 0 ]; then
        ret_install_oir0_v0=''
        return "${__status}"
    fi
    local command_3
    command_3="$(mktemp -d -- "${bin_dir_15}/.oir-install.XXXXXX")"
    __status=$?
    if [ "${__status}" != 0 ]; then
        ret_install_oir0_v0=''
        return "${__status}"
    fi
    local stage_18="${command_3}"
    oir_stage="${stage_18}"; trap 'rm -rf -- "$oir_stage"' EXIT
    __status=$?
    if [ "${__status}" != 0 ]; then
        ret_install_oir0_v0=''
        return "${__status}"
    fi
    local archive_19="${stage_18}/oir.tar.gz"
    local binary_20="${stage_18}/oir"
    local url_21="https://github.com/dector/oir/releases/download/latest/oir-linux-${arch_13}-latest.tar.gz"
    curl -fsSL --output "${archive_19}" "${url_21}"
    __status=$?
    if [ "${__status}" != 0 ]; then
        ret_install_oir0_v0=''
        return "${__status}"
    fi
    tar -xOzf "${archive_19}" oir > "${binary_20}"
    __status=$?
    if [ "${__status}" != 0 ]; then
        ret_install_oir0_v0=''
        return "${__status}"
    fi
    test -s "${binary_20}" && chmod 755 -- "${binary_20}"
    __status=$?
    if [ "${__status}" != 0 ]; then
        ret_install_oir0_v0=''
        return "${__status}"
    fi
    # Publish atomically without replacing a file or symlink created during the download.
    ln -T -- "${binary_20}" "${dest_16}"
    __status=$?
    if [ "${__status}" != 0 ]; then
        ret_install_oir0_v0=''
        return "${__status}"
    fi
    echo "Installed oir to ${dest_16}"
}

install_oir__0_v0
__status=$?
if [ "${__status}" != 0 ]; then
    exit "${__status}"
fi
