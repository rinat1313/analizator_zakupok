# Agent context

Проектные правила: `.cursor/rules/` (в т.ч. `alwaysApply` → обязательный skill)
Субагенты: `.cursor/agents/` (`lead`, `developer`, `analyst`, `tester`, `llm-specialist`)
Skill поступления задачи: `/postuplenie-zadachi`

При **любом** запросе пользователя на работу или разбор в этом репозитории сначала применяй skill `postuplenie-zadachi` — не только при явном «новом ТЗ».
