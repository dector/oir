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
    local os_12="${command_0}"
    local command_1
    command_1="$(uname -m)"
    __status=$?
    if [ "${__status}" != 0 ]; then
        ret_install_oir0_v0=''
        return "${__status}"
    fi
    local machine_13="${command_1}"
    local arch_14=""
    if [ "$(( $([ "_${os_12}" != "_Linux" ]; echo $?) && $([ "_${machine_13}" != "_x86_64" ]; echo $?) ))" != 0 ]; then
        arch_14="amd64"
    elif [ "$(( $([ "_${os_12}" != "_Linux" ]; echo $?) && $([ "_${machine_13}" != "_aarch64" ]; echo $?) ))" != 0 ]; then
        arch_14="arm64"
    else
        local error_15="Unsupported platform: ${os_12}/${machine_13} (expected Linux AMD64 or ARM64)."
        printf '%s
' "${error_15}" >&2
        __status=$?
        ret_install_oir0_v0=''
        return 1
    fi
    local command_2
    command_2="$(id -u)"
    __status=$?
    if [ "${__status}" != 0 ]; then
        ret_install_oir0_v0=''
        return "${__status}"
    fi
    local uid_16="${command_2}"
    local bin_dir_17="/usr/local/bin"
    if [ "$([ "_${uid_16}" != "_0" ]; echo $?)" != 0 ]; then
        printf '%s
' 'Running as root; oir will be installed in /usr/local/bin.' >&2
        __status=$?
    else
        test -n "$HOME"
        __status=$?
        if [ "${__status}" != 0 ]; then
            printf '%s
' 'HOME must be set.' >&2
            __status=$?
            ret_install_oir0_v0=''
            return 1
        fi
        local command_3
        command_3="$(printf '%s' "$HOME/.local/bin")"
        __status=$?
        if [ "${__status}" != 0 ]; then
            ret_install_oir0_v0=''
            return "${__status}"
        fi
        bin_dir_17="${command_3}"
    fi
    local dest_18="${bin_dir_17}/oir"
    test ! -e "${dest_18}" && test ! -L "${dest_18}"
    __status=$?
    if [ "${__status}" != 0 ]; then
        local error_19="${dest_18} already exists. To update an existing oir install, run: oir self up"
        printf '%s
' "${error_19}" >&2
        __status=$?
        ret_install_oir0_v0=''
        return 1
    fi
    mkdir -p -- "${bin_dir_17}"
    __status=$?
    if [ "${__status}" != 0 ]; then
        ret_install_oir0_v0=''
        return "${__status}"
    fi
    local command_4
    command_4="$(mktemp -d -- "${bin_dir_17}/.oir-install.XXXXXX")"
    __status=$?
    if [ "${__status}" != 0 ]; then
        ret_install_oir0_v0=''
        return "${__status}"
    fi
    local stage_20="${command_4}"
    oir_stage="${stage_20}"; trap 'rm -rf -- "$oir_stage"' EXIT
    __status=$?
    if [ "${__status}" != 0 ]; then
        ret_install_oir0_v0=''
        return "${__status}"
    fi
    local archive_21="${stage_20}/oir.tar.gz"
    local binary_22="${stage_20}/oir"
    local url_23="https://github.com/dector/oir/releases/download/latest/oir-linux-${arch_14}-latest.tar.gz"
    curl -fsSL --output "${archive_21}" "${url_23}"
    __status=$?
    if [ "${__status}" != 0 ]; then
        ret_install_oir0_v0=''
        return "${__status}"
    fi
    tar -xOzf "${archive_21}" oir > "${binary_22}"
    __status=$?
    if [ "${__status}" != 0 ]; then
        ret_install_oir0_v0=''
        return "${__status}"
    fi
    test -s "${binary_22}" && chmod 755 -- "${binary_22}"
    __status=$?
    if [ "${__status}" != 0 ]; then
        ret_install_oir0_v0=''
        return "${__status}"
    fi
    # Publish atomically without replacing a file or symlink created during the download.
    ln -T -- "${binary_22}" "${dest_18}"
    __status=$?
    if [ "${__status}" != 0 ]; then
        ret_install_oir0_v0=''
        return "${__status}"
    fi
    echo "Installed oir to ${dest_18}"
}

install_oir__0_v0
__status=$?
if [ "${__status}" != 0 ]; then
    exit "${__status}"
fi
