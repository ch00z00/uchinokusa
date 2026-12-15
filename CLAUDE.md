# Claude Code Spec-Driven Development

Kiro-style Spec Driven Development implementation using claude code slash commands, hooks and agents.

## Project Context

### Paths
- Steering: `.kiro/steering/`
- Specs: `.kiro/specs/`
- Commands: `.claude/commands/`

### Steering vs Specification

**Steering** (`.kiro/steering/`) - Guide AI with project-wide rules and context
**Specs** (`.kiro/specs/`) - Formalize development process for individual features

### Active Specifications
- `household-plant-care-mvp`: 家族で共有できる室内観葉植物の管理アプリ（uchinokusa）のMVP
- `weather-advice`: Phase 2。天気（Open-Meteo）× 植物マスタ × 置き場所による助言（水やりの要否・日差し・気温・風）
- Check `.kiro/specs/` for active specifications
- Use `/kiro:spec-status [feature-name]` to check progress

## Development Guidelines
- Think in English, but generate responses in Japanese (思考は英語、回答の生成は日本語で行うように)
- バックエンドとアプリは、別々のエージェントが並行して進める。自分の担当（バックエンド／アプリ）がユーザーの指示からわからないときは、作業の前にユーザーに聞く
  - バックエンド担当：作業を再開するときは、まず `HANDOFF.md` を読む
  - アプリ（`mobile/`）担当：作業を再開するときは、まず `HANDOFF-mobile.md` を読む
  - コミットとpushは、自分の担当のファイルだけをパスで指定して行う（`git add -A` や `git add .` は使わない）。担当のファイルは各 HANDOFF に書いてある
  - API の仕様は `api/openapi.yaml` が唯一の正で、変えるのはバックエンド担当だけ。アプリ担当は、問題があれば `HANDOFF-mobile.md` の「バックエンドへの依頼」に書く
- 実装は `/kiro:spec-impl household-plant-care-mvp <タスク番号>` で1タスクずつ進め、各タスクで「何を・なぜ」を説明し、ユーザーの確認をもらってから次へ進む（ユーザーはバックエンドの実装経験を積みたい）
- デザイン（Figma での作業を含む）と、モバイルアプリ（`mobile/`）の画面・部品の実装では、必ず `.kiro/steering/design.md` を読んで従う（OS の標準部品とアプリのデザインシステムの使い分け、Figma とコードの名前のそろえ方）

## Workflow

### Phase 0: Steering (Optional)
`/kiro:steering` - Create/update steering documents
`/kiro:steering-custom` - Create custom steering for specialized contexts

Note: Optional for new features or small additions. You can proceed directly to spec-init.

### Phase 1: Specification Creation
1. `/kiro:spec-init [detailed description]` - Initialize spec with detailed project description
2. `/kiro:spec-requirements [feature]` - Generate requirements document
3. `/kiro:spec-design [feature]` - Interactive: "Have you reviewed requirements.md? [y/N]"
4. `/kiro:spec-tasks [feature]` - Interactive: Confirms both requirements and design review

### Phase 2: Progress Tracking
`/kiro:spec-status [feature]` - Check current progress and phases

## Development Rules
1. **Consider steering**: Run `/kiro:steering` before major development (optional for new features)
2. **Follow 3-phase approval workflow**: Requirements → Design → Tasks → Implementation
3. **Approval required**: Each phase requires human review (interactive prompt or manual)
4. **No skipping phases**: Design requires approved requirements; Tasks require approved design
5. **Update task status**: Mark tasks as completed when working on them
6. **Keep steering current**: Run `/kiro:steering` after significant changes
7. **Check spec compliance**: Use `/kiro:spec-status` to verify alignment

## Steering Configuration

### Current Steering Files
Managed by `/kiro:steering` command. Updates here reflect command changes.

### Active Steering Files
- `product.md`: Always included - Product context and business objectives
- `tech.md`: Always included - Technology stack and architectural decisions
- `structure.md`: Always included - File organization and code patterns

### Custom Steering Files
- `design.md`: Conditional（`mobile/**/*`、`docs/design/**/*`）- デザインと画面の実装の方針。デザインや `mobile/` の作業では必ず読む
<!-- Added by /kiro:steering-custom command -->
<!-- Format:
- `filename.md`: Mode - Pattern(s) - Description
  Mode: Always|Conditional|Manual
  Pattern: File patterns for Conditional mode
-->

### Inclusion Modes
- **Always**: Loaded in every interaction (default)
- **Conditional**: Loaded for specific file patterns (e.g., "*.test.js")
- **Manual**: Reference with `@filename.md` syntax
