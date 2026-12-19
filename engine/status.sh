#!/bin/bash
# Status centralizado - exibe todas as specs em andamento, concluídas e com erro
# Mac/Linux

set -euo pipefail

AGENTFACTORY_ROOT="${AGENTFACTORY_ROOT:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}"
source "$AGENTFACTORY_ROOT/engine/load-config.sh"

SPECS_DIR="$SPECS_DIR"
STATE_FILE="$AGENTFACTORY_ROOT/engine/state.json"

log() { echo "[$(date '+%H:%M:%S')] [status] $1"; }

list_specs() {
    echo ""
    echo "========================================="
    echo "  AgentFactory - Status de Specs"
    echo "========================================="
    echo ""

    # Specs pendentes
    local pending_count=0
    if [[ -d "$SPECS_DIR/pending" ]]; then
        pending_count=$(find "$SPECS_DIR/pending" -name "*.yaml" -type f 2>/dev/null | wc -l)
    fi
    echo "📋 Pending: $pending_count"
    if [[ $pending_count -gt 0 ]]; then
        find "$SPECS_DIR/pending" -name "*.yaml" -type f 2>/dev/null | while read -f spec; do
            echo "   • $(basename "$spec")"
        done
    fi
    echo ""

    # Specs aprovadas
    local approved_count=0
    if [[ -d "$SPECS_DIR/approved" ]]; then
        approved_count=$(find "$SPECS_DIR/approved" -name "*.yaml" -type f 2>/dev/null | wc -l)
    fi
    echo "✅ Approved: $approved_count"
    if [[ $approved_count -gt 0 ]]; then
        find "$SPECS_DIR/approved" -name "*.yaml" -type f 2>/dev/null | while read -f spec; do
            local sid=$(yq -r '.spec_id // "?"' "$spec" 2>/dev/null || echo "?")
            echo "   • $(basename "$spec") [id: $sid]"
        done
    fi
    echo ""

    # Specs em andamento (done/)
    local doing_count=0
    if [[ -d "$SPECS_DIR/done" ]]; then
        doing_count=$(find "$SPECS_DIR/done" -name "*.yaml" -type f 2>/dev/null | wc -l)
    fi
    echo "🔄 Em andamento: $doing_count"
    if [[ -f "$STATE_FILE" ]]; then
        local current_spec=$(yq -r '.current_spec // "?"' "$STATE_FILE" 2>/dev/null || echo "?")
        local current_stage=$(yq -r '.current_stage // "?"' "$STATE_FILE" 2>/dev/null || echo "?")
        echo "   • Atual: $(basename "$current_spec") [stage: $current_stage]"
    fi
    echo ""

    # Specs em review
    local review_count=0
    if [[ -d "$SPECS_DIR/review" ]]; then
        review_count=$(find "$SPECS_DIR/review" -name "*.md" -type f 2>/dev/null | wc -l)
    fi
    echo "👀 Review: $review_count"
    if [[ $review_count -gt 0 ]]; then
        find "$SPECS_DIR/review" -name "*.md" -type f 2>/dev/null | while read -f rev; do
            echo "   • $(basename "$rev")"
        done
    fi
    echo ""

    # Specs com erro
    local error_count=0
    if [[ -d "$SPECS_DIR/error" ]]; then
        error_count=$(find "$SPECS_DIR/error" -name "*.error.yaml" -type f 2>/dev/null | wc -l)
    fi
    echo "❌ Erro: $error_count"
    if [[ $error_count -gt 0 ]]; then
        find "$SPECS_DIR/error" -name "*.error.yaml" -type f 2>/dev/null | while read -f err; do
            echo "   • $(basename "$err")"
        done
    fi
    echo ""

    # Specs arquivadas (concluídas)
    local archived_count=0
    if [[ -d "$SPECS_DIR/archive" ]]; then
        archived_count=$(find "$SPECS_DIR/archive" -name "*.yaml" -type f 2>/dev/null | wc -l)
    fi
    echo "📦 Arquivadas (concluídas): $archived_count"
    echo ""
}

list_specs