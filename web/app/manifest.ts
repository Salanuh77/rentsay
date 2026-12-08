import type { MetadataRoute } from "next";
export default function manifest(): MetadataRoute.Manifest {
 return {name:"RentSay",short_name:"RentSay",description:"Tenant reviews and sourced rental property records.",start_url:"/",display:"browser",background_color:"#faf9f5",theme_color:"#26273f",icons:[{src:"/brand/rentsay-mark.svg",sizes:"any",type:"image/svg+xml"},{src:"/brand/rentsay-512.png",sizes:"512x512",type:"image/png"}]};
}
