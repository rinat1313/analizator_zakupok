# Agent context

Проектные правила: `.cursor/rules/`
Субагенты: `.cursor/agents/` (`lead`, `developer`, `analyst`, `tester`, `llm-specialist`)
Skill поступления задачи: `/postuplenie-zadachi`

При новой задаче сначала применяй skill `postuplenie-zadachi`.
Когда результат принят (проверки ок) — влить ветку в `main`, не оставлять работу только на feature-ветке.
