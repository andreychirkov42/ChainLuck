import js from '@eslint/js'
import { defineConfigWithVueTs, vueTsConfigs } from '@vue/eslint-config-typescript'
import prettier from 'eslint-config-prettier/flat'
import vue from 'eslint-plugin-vue'

export default defineConfigWithVueTs(
  js.configs.recommended,
  vue.configs['flat/essential'],
  vueTsConfigs.recommended,
  prettier,
)
