#!/bin/bash
# AgentFactory Installer - Mac/Linux (wrapper para binário Go)

set -euo pipefail

AGENTFACTORY_ROOT="${1:-$HOME/AgentFactory}"
REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"

export AGENTFACTORY_ROOT

echo "🚀 Instalando AgentFactory em $AGENTFACTORY_ROOT"

# Compilar e executar instalador Go se Go estiver disponível
if command -v go &> /dev/null; then
    cd "$REPO_ROOT/install"
    go build -o "$REPO_ROOT/agentfactory-install" ./install.go
    "$REPO_ROOT/agentfactory-install" "$AGENTFACTORY_ROOT"
else
    echo "⚠️  Go não encontrado. Execute manualmente após instalar Go:"
    echo "   cd $REPO_ROOT/install && go run install.go $AGENTFACTORY_ROOT"
fi