const config = new URLSearchParams(location.hash.slice(1));
if (!window.initAliyunCaptcha) {
  document.body.textContent = "验证组件加载失败，请检查网络或使用密码登录。";
} else {
  window.initAliyunCaptcha({
    SceneId: config.get("sceneId"),
    prefix: config.get("prefix"),
    region: config.get("region"),
    language: "cn",
    mode: "embed",
    immediate: true,
    element: "#captcha",
    button: "#button",
    slideStyle: { width: Math.min(350, innerWidth - 24), height: 40 },
    captchaVerifyCallback: (proof) =>
      new Promise((resolve) => {
        function result(e) {
          if (e.source !== parent || typeof e.data?.verified !== "boolean")
            return;
          removeEventListener("message", result);
          resolve({
            captchaResult: e.data.verified,
            bizResult: e.data.verified,
          });
        }
        addEventListener("message", result);
        parent.postMessage({ proof }, location.origin);
      }),
    onBizResultCallback: () => {},
    getInstance: () => {},
  });
}
