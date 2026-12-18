import { defineConfig, globalIgnores } from "eslint/config";
import nextVitals from "eslint-config-next/core-web-vitals";
import nextTs from "eslint-config-next/typescript";

// Клиентский модуль ("use client"), тянущий хоть одно РЕАЛЬНОЕ (не type-only)
// значение из бочки сущности (@/entities/<name>, без под-пути), тянет с собой
// и её server-only API (index.ts экспортирует их вперемешку с типами/UI) —
// Next.js падает уже на сборке, но только когда до этого файла реально
// доходит бандлер, а не при каждом линте. import/no-restricted-paths здесь
// не подходит буквально: граница проходит не по пути файла (views/*/ui и
// widgets/*/ui выглядят одинаково — server- и client-компоненты вперемешку),
// а по директиве "use client" в его теле, которую no-restricted-paths не
// видит. Отдельное локальное правило вместо него.
const noClientEntityBarrelValue = {
  rules: {
    "no-value-import": {
      meta: {
        type: "problem",
        docs: {
          description:
            "клиентские модули не импортируют значения из бочки @/entities/* — та реэкспортирует server-only API; импортировать типы через `type`, значения — напрямую из .../model/*",
        },
        schema: [],
      },
      create(context) {
        let isClientFile = false;
        return {
          Program(node) {
            isClientFile = node.body.some(
              (stmt) => stmt.type === "ExpressionStatement" && stmt.directive === "use client",
            );
          },
          ImportDeclaration(node) {
            if (!isClientFile || node.importKind === "type") return;
            if (!/^@\/entities\/[^/]+$/.test(node.source.value)) return;
            const hasValueSpecifier = node.specifiers.some(
              (s) => s.type !== "ImportSpecifier" || s.importKind !== "type",
            );
            if (hasValueSpecifier) {
              context.report({
                node,
                message: `клиентский модуль не должен импортировать значения из "${node.source.value}" (бочка реэкспортирует server-only API) — используйте \`import type\` или импортируйте напрямую из .../model/*`,
              });
            }
          },
        };
      },
    },
  },
};

const eslintConfig = defineConfig([
  ...nextVitals,
  ...nextTs,
  {
    plugins: { local: noClientEntityBarrelValue },
    rules: {
      // useActionState требует фиксированную сигнатуру (state, formData) —
      // параметр, не нужный конкретному экшену, всё равно должен остаться
      // в аргументах. _-префикс — обычный способ показать это осознанно.
      "@typescript-eslint/no-unused-vars": ["warn", { argsIgnorePattern: "^_" }],
      "local/no-value-import": "error",
    },
  },
  // Override default ignores of eslint-config-next.
  globalIgnores([
    // Default ignores of eslint-config-next:
    ".next/**",
    "out/**",
    "build/**",
    "next-env.d.ts",
  ]),
]);

export default eslintConfig;
