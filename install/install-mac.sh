#!/bin/bash
# AgentFactory Installer - Mac/Linux

set -euo pipefail

AGENTFACTORY_ROOT="${1:-$HOME/AgentFactory}"
REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"

echo "🚀 Instalando AgentFactory em $AGENTFACTORY_ROOT"

check_deps() {
    local deps=("fswatch" "yq" "jq" "git")
    local missing=()

    for dep in "${deps[@]}"; do
        if ! command -v "$dep" &> /dev/null; then
            missing+=("$dep")
        fi
    done

    if [[ ${#missing[@]} -gt 0 ]]; then
        echo "⚠️  Dependências faltando: ${missing[*]}"
        echo "   Instale com: brew install ${missing[*]}"
        read -p "Continuar mesmo assim? (y/n) " -n 1 -r
        echo
        [[ ! $REPLY =~ ^[Yy]$ ]] && exit 1
    fi

    for cli in kiro gh claude; do
        if ! command -v "$cli" &> /dev/null; then
            echo "⚠️  $cli não encontrado no PATH"
        fi
    done
}

create_structure() {
    mkdir -p "$AGENTFACTORY_ROOT"/{engine,specs/{pending,approved,done,review,archive},harnesses/{kiro,copilot,claude},skills,hooks,logs}
}

copy_files() {
    cp -r "$REPO_ROOT/engine"/* "$AGENTFACTORY_ROOT/engine/"
    cp -r "$REPO_ROOT/harnesses"/* "$AGENTFACTORY_ROOT/harnesses/"
    cp -r "$REPO_ROOT/hooks"/* "$AGENTFACTORY_ROOT/hooks/"
    cp "$REPO_ROOT/config.yaml" "$AGENTFACTORY_ROOT/"
}

set_permissions() {
    chmod +x "$AGENTFACTORY_ROOT"/engine/*.sh
    chmod +x "$AGENTFACTORY_ROOT"/harnesses/*/invoke.sh
    chmod +x "$AGENTFACTORY_ROOT"/harnesses/*/watcher.sh
    chmod +x "$AGENTFACTORY_ROOT"/hooks/*.sh
}

create_launch_agents() {
    local plist_dir="$HOME/Library/LaunchAgents"
    mkdir -p "$plist_dir"

    for harness in kiro copilot claude; do
        cat > "$plist_dir/com.agentfactory.$harness.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key><string>com.agentfactory.$harness</string>
    <key>ProgramArguments</key>
    <array>
        <string>$AGENTFACTORY_ROOT/harnesses/$harness/watcher.sh</string>
    </array>
    <key>RunAtLoad</key><true/>
    <key>KeepAlive</key><true/>
    <key>EnvironmentVariables</key>
    <dict>
        <key>AGENTFACTORY_ROOT</key><string>$AGENTFACTORY_ROOT</string>
    </dict>
    <key>StandardOutPath</key><string>$AGENTFACTORY_ROOT/logs/$harness.log</string>
    <key>StandardErrorPath</key><string>$AGENTFACTORY_ROOT/logs/$harness.error.log</string>
</dict>
</plist>
EOF
    done

    mkdir -p "$AGENTFACTORY_ROOT/logs"
}

load_launch_agents() {
    for harness in kiro copilot claude; do
        launchctl unload "$HOME/Library/LaunchAgents/com.agentfactory.$harness.plist" 2>/dev/null || true
        launchctl load "$HOME/Library/LaunchAgents/com.agentfactory.$harness.plist"
    done
}

setup_shell() {
    local shell_rc=""
    [[ -f "$HOME/.zshrc" ]] && shell_rc="$HOME/.zshrc"
    [[ -f "$HOME/.bashrc" ]] && shell_rc="$HOME/.bashrc"

    if [[ -n "$shell_rc" ]]; then
        grep -q "AGENTFACTORY_ROOT" "$shell_rc" || echo "export AGENTFACTORY_ROOT=\"$AGENTFACTORY_ROOT\"" >> "$shell_rc"
        echo "✅ AGENTFACTORY_ROOT adicionado ao $shell_rc"
    fi
}

check_deps
create_structure
copy_files
set_permissions
create_launch_agents
load_launch_agents
setup_shell

echo ""
echo "✅ Instalação completa!"
echo "📁 Specs em: $AGENTFACTORY_ROOT/specs/pending/"
echo "🔧 Watchers rodando como LaunchAgents (kiro, copilot, claude)"
echo "📝 Logs em: $AGENTFACTORY_ROOT/logs/"
echo ""
echo "🚀 Para testar:"
echo "   cp sua-spec.yaml $AGENTFACTORY_ROOT/specs/pending/"
echo "   mv $AGENTFACTORY_ROOT/specs/pending/sua-spec.yaml $AGENTFACTORY_ROOT/specs/approved/"
echo ""
echo "🔄 Para reiniciar watchers: launchctl kickstart -k gui/\$(id -u)/com.agentfactory.kiro"