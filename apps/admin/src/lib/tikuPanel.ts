// 题库维护面板内嵌挂载于主服务管理端口的 /panel/（保持独立维护会话），维护环境可用环境变量覆盖。
const configured = (import.meta.env.VITE_TIKU_PANEL_URL as string | undefined)?.trim()

export const tikuPanelUrl = configured && configured.length > 0 ? configured : '/panel/'

export function openTikuPanel() {
  window.open(tikuPanelUrl, '_blank', 'noopener,noreferrer')
}
