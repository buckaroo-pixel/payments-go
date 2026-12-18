// Серверная часть entities/avatar: запросы к core-api (server-only), не в
// бочке index.ts — её импортируют и клиентские компоненты.
export { fetchAvatarPreview, fetchUserAvatar, getAvatarCatalog, getUserAvatarFrame } from "./api/avatar-api";
