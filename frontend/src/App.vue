<script setup lang="ts">
import GameList from './components/GameList.vue'
import LobbyFooter from './components/LobbyFooter.vue'
import LobbyHeader from './components/LobbyHeader.vue'
</script>

<template>
  <main>
    <LobbyHeader />
    <GameList />
  </main>
  <LobbyFooter />
</template>

<style scoped>
main {
  container: lobby / inline-size;
}
</style>
