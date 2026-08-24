# Agent context

Проектные правила: `.cursor/rules/`
Субагенты: `.cursor/agents/` (`lead`, `developer`, `analyst`, `tester`, `llm-specialist`)
Skill поступления задачи: `/postuplenie-zadachi`

При поступлении любой задачи (ТЗ, фича, баг, зависание, доработка — в том числе коротким сообщением) сначала применяй skill `postuplenie-zadachi`. Исключение — запросы без изменений в репозитории.
