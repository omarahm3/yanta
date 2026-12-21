#!/bin/bash
set -e

RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

GITHUB_REPO="omarahm3/yanta"
MINISIGN_PUBKEY="U0yL7Zix0QvOZ6pp7xZ9HYzPDGLvgSu25IfTsOInUYeMwQl5hT2l4rSN"
# Releases are signed with SLH-DSA (post-quantum); only minisign >= 2.0 can verify them.
MINISIGN_VERSION="2.0.1"
MINISIGN_SHA256="a6e6f0eb5affcd13b730fcd04acc0537c9260ef03eee0b510af2c35255c4273d"
MINISIGN=""
INSTALL_DIR="/usr/local/bin"
TMP_DIR=$(mktemp -d)

cleanup() {
    rm -rf "$TMP_DIR"
}
trap cleanup EXIT

print_info() {
    echo -e "${BLUE}[INFO]${NC} $1"
}

print_success() {
    echo -e "${GREEN}[SUCCESS]${NC} $1"
}

print_warning() {
    echo -e "${YELLOW}[WARNING]${NC} $1"
}

print_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

detect_os() {
    if [ -f /etc/os-release ]; then
        . /etc/os-release
        OS=$ID
        OS_LIKE=$ID_LIKE
        OS_VERSION=$VERSION_ID
    else
        print_error "Cannot detect OS. /etc/os-release not found."
        exit 1
    fi
}

check_root() {
    if [ "$EUID" -ne 0 ]; then
        print_warning "Not running as root. Will attempt to use sudo for installation."
        SUDO="sudo"
    else
        SUDO=""
    fi
}

resolve_version() {
    if [ -n "$YANTA_VERSION" ]; then
        VERSION="${YANTA_VERSION#v}"
        if [ -z "$VERSION" ]; then
            print_error "YANTA_VERSION is set but empty."
            exit 1
        fi
        print_info "Requested version: v$VERSION"
        return
    fi

    print_info "Fetching latest release version..."

    if command -v curl >/dev/null 2>&1; then
        VERSION=$(curl -sSL "https://api.github.com/repos/$GITHUB_REPO/releases/latest" | grep '"tag_name":' | sed -E 's/.*"v([^"]+)".*/\1/')
    elif command -v wget >/dev/null 2>&1; then
        VERSION=$(wget -qO- "https://api.github.com/repos/$GITHUB_REPO/releases/latest" | grep '"tag_name":' | sed -E 's/.*"v([^"]+)".*/\1/')
    else
        print_error "Neither curl nor wget found. Please install one of them."
        exit 1
    fi
    
    if [ -z "$VERSION" ]; then
        print_error "Failed to fetch latest version."
        exit 1
    fi
    
    print_info "Latest version: v$VERSION"
}

download_file() {
    local url=$1
    local output=$2
    
    if command -v curl >/dev/null 2>&1; then
        if ! curl -fsSL -o "$output" "$url"; then
            return 1
        fi
    elif command -v wget >/dev/null 2>&1; then
        if ! wget -qO "$output" "$url"; then
            return 1
        fi
    else
        print_error "Neither curl nor wget found."
        exit 1
    fi
    
    return 0
}

ensure_minisign() {
    if command -v minisign >/dev/null 2>&1; then
        local major
        major=$(minisign -v 2>/dev/null | awk '{print $2}' | cut -d. -f1)
        if [ "${major:-0}" -ge 2 ]; then
            MINISIGN="minisign"
            return 0
        fi
        print_info "System minisign is older than 2.0 and cannot verify SLH-DSA signatures; fetching minisign $MINISIGN_VERSION."
    fi

    local arch
    case "$(uname -m)" in
        x86_64|amd64) arch="x86_64" ;;
        aarch64|arm64) arch="aarch64" ;;
        *) print_error "Unsupported CPU architecture for minisign download: $(uname -m)"; exit 1 ;;
    esac
    local tarball="$TMP_DIR/minisign.tar.gz"
    if ! download_file "https://github.com/jedisct1/minisign/releases/download/$MINISIGN_VERSION/minisign-$MINISIGN_VERSION-linux.tar.gz" "$tarball"; then
        print_error "Failed to download minisign $MINISIGN_VERSION."
        exit 1
    fi
    if ! echo "$MINISIGN_SHA256  $tarball" | sha256sum -c - >/dev/null 2>&1; then
        print_error "minisign download does not match the pinned checksum."
        exit 1
    fi
    tar xzf "$tarball" -C "$TMP_DIR" "minisign-linux/$arch/minisign" 2>/dev/null
    MINISIGN="$TMP_DIR/minisign-linux/$arch/minisign"
    chmod +x "$MINISIGN"
}

verify_package() {
    local pkg=$1
    local base="https://github.com/$GITHUB_REPO/releases/download/v$VERSION"

    if [ -z "$MINISIGN_PUBKEY" ]; then
        print_error "MINISIGN_PUBKEY is not set in this installer; refusing to install an unverified package."
        exit 1
    fi
    ensure_minisign
    if ! download_file "$base/SHA256SUMS" "$TMP_DIR/SHA256SUMS" || ! download_file "$base/SHA256SUMS.minisig2" "$TMP_DIR/SHA256SUMS.minisig2"; then
        print_error "v$VERSION has no signed SHA256SUMS; only releases with SHA256SUMS and SHA256SUMS.minisig2 can be installed by this script."
        exit 1
    fi
    if ! "$MINISIGN" -Vm "$TMP_DIR/SHA256SUMS" -x "$TMP_DIR/SHA256SUMS.minisig2" -P "$MINISIGN_PUBKEY"; then
        print_error "SHA256SUMS signature verification failed."
        exit 1
    fi
    if ! awk -v f="$pkg" '$2 == f' "$TMP_DIR/SHA256SUMS" | grep -E '^[0-9a-f]{64}  ' > "$TMP_DIR/pkg.sum"; then
        print_error "$pkg is not listed in SHA256SUMS."
        exit 1
    fi
    if ! (cd "$TMP_DIR" && sha256sum -c pkg.sum); then
        print_error "Checksum mismatch for $pkg."
        exit 1
    fi
}

install_arch() {
    print_info "Installing Yanta for Arch Linux..."
    
    local missing_deps=()
    for dep in gtk4 webkitgtk-6.0 wl-clipboard xclip; do
        if ! pacman -Qi "$dep" >/dev/null 2>&1; then
            missing_deps+=("$dep")
        fi
    done
    
    if [ ${#missing_deps[@]} -gt 0 ]; then
        print_info "Installing dependencies: ${missing_deps[*]}"
        $SUDO pacman -S --noconfirm "${missing_deps[@]}"
    fi
    
    local pkg_file="yanta-v${VERSION}-1-x86_64.pkg.tar.zst"
    local download_url="https://github.com/$GITHUB_REPO/releases/download/v$VERSION/$pkg_file"
    
    print_info "Downloading $pkg_file..."
    if ! download_file "$download_url" "$TMP_DIR/$pkg_file"; then
        print_error "Failed to download package from $download_url"
        print_info "Please check if the release exists at: https://github.com/$GITHUB_REPO/releases/tag/v$VERSION"
        exit 1
    fi
    
    verify_package "$pkg_file"

    print_info "Installing package..."
    $SUDO pacman -U --noconfirm "$TMP_DIR/$pkg_file"
    
    print_success "Yanta installed successfully!"
}

install_ubuntu() {
    print_info "Installing Yanta for Ubuntu/Debian..."

    local glibc
    glibc=$(getconf GNU_LIBC_VERSION | awk '{print $2}')
    if [ "$(printf '%s\n' 2.38 "$glibc" | sort -V | head -1)" != 2.38 ]; then
        print_error "Yanta requires glibc >= 2.38 (Ubuntu 24.04+ / Debian 13+); found $glibc"
        exit 1
    fi
    
    print_info "Updating package cache..."
    $SUDO apt-get update -qq
    
    local deps=(libgtk-4-1 libwebkitgtk-6.0-4 wl-clipboard xclip)
    local missing_deps=()
    
    for dep in "${deps[@]}"; do
        if ! dpkg -l "$dep" >/dev/null 2>&1; then
            missing_deps+=("$dep")
        fi
    done
    
    if [ ${#missing_deps[@]} -gt 0 ]; then
        print_info "Installing dependencies: ${missing_deps[*]}"
        $SUDO apt-get install -y "${missing_deps[@]}"
    fi
    
    local deb_file="yanta_v${VERSION}_amd64.deb"
    local download_url="https://github.com/$GITHUB_REPO/releases/download/v$VERSION/$deb_file"
    
    print_info "Downloading $deb_file..."
    if ! download_file "$download_url" "$TMP_DIR/$deb_file"; then
        print_error "Failed to download package from $download_url"
        print_info "Please check if the release exists at: https://github.com/$GITHUB_REPO/releases/tag/v$VERSION"
        exit 1
    fi
    
    verify_package "$deb_file"

    print_info "Installing package..."
    $SUDO dpkg -i "$TMP_DIR/$deb_file"
    
    $SUDO apt-get install -f -y
    
    print_success "Yanta installed successfully!"
}

main() {
    echo ""
    echo "╔═══════════════════════════════════════╗"
    echo "║   Yanta Installation Script           ║"
    echo "║   Yet Another Note Taking App         ║"
    echo "╚═══════════════════════════════════════╝"
    echo ""
    
    detect_os
    print_info "Detected OS: $OS"
    
    check_root
    resolve_version
    
    if [[ "$OS" =~ ^(arch|manjaro|endeavouros|cachyos|artix|garuda)$ ]] || [[ "$OS_LIKE" == *"arch"* ]]; then
        install_arch
    elif [[ "$OS" =~ ^(ubuntu|debian|pop|linuxmint|elementary|zorin)$ ]] || [[ "$OS_LIKE" == *"debian"* ]] || [[ "$OS_LIKE" == *"ubuntu"* ]]; then
        install_ubuntu
    else
        print_error "Unsupported OS: $OS"
        print_info "Currently supported: Arch Linux (and derivatives), Ubuntu/Debian (and derivatives)"
        print_info "Please install manually from: https://github.com/$GITHUB_REPO/releases"
        exit 1
    fi
    
    echo ""
    print_success "Installation complete!"
    echo ""
}

main
