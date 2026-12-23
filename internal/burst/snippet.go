// Snippet dari CalcResult yang sama, nama profil dari profileName (§12.9).
// Snippet tidak pernah memuat password, token, atau alamat router.
package burst

import (
        "fmt"
        "strings"
)

// Kinds nama snippet resmi (kunci map, kontrak JSON Lampiran A.3).
const (
        KindPPP      = "ppp"
        KindHotspot  = "hotspot"
        KindQueue    = "queue"
        KindRadius   = "radius"
        KindStaticIP = "staticIp"
)

// Snippets menghasilkan 5 snippet dari 1 string rate-limit yang sama.
// Format string rate-limit: <maxUp>/<maxDown> <burstUp>/<burstDown> <thrUp>/<thrDown> <time>/<time> <priority> <limitUp>/<limitDown>
func Snippets(rateLimit, profileName string) map[string]string {
        rl := rateLimit
        f := strings.Fields(rl)
        max, burst, thr := f[0], f[1], f[2]
        timeS := withSeconds(f[3])    // "8/8" -> "8s/8s"
        priority := f[4] + "/" + f[4] // "8" -> "8/8"
        lat := f[5]
        return map[string]string{
                KindPPP:     fmt.Sprintf(`/ppp/profile/set [find name="%s"] rate-limit="%s"`, profileName, rl),
                KindHotspot: fmt.Sprintf(`/ip/hotspot/user/profile/set [find name="%s"] rate-limit="%s"`, profileName, rl),
                KindQueue: fmt.Sprintf(
                        `/queue/simple/set [find name="%s"] max-limit=%s burst-limit=%s burst-threshold=%s burst-time=%s limit-at=%s priority=%s`,
                        profileName, max, burst, thr, timeS, lat, priority),
                KindRadius: fmt.Sprintf(`Mikrotik-Rate-Limit = "%s"`, rl),
                KindStaticIP: fmt.Sprintf(
                        `/queue/simple/add name="%s" target=<IP_PELANGGAN>/32 max-limit=%s burst-limit=%s burst-threshold=%s burst-time=%s limit-at=%s priority=%s`,
                        profileName, max, burst, thr, timeS, lat, priority),
        }
}

func withSeconds(field string) string {
        sides := strings.Split(field, "/")
        for i, s := range sides {
                if !strings.HasSuffix(s, "s") {
                        sides[i] = s + "s"
                }
        }
        return strings.Join(sides, "/")
}

// CalcFull gabungan Calc + Snippets agar selalu dari 1 CalcResult yang sama,
// dihitung ulang di server, tidak pernah dipercaya dari browser (§4.9).
func CalcFull(in Input) (string, map[string]string, []string, error) {
        res, err := Calc(in)
        if err != nil {
                return "", nil, nil, err
        }
        return res.RateLimit, Snippets(res.RateLimit, in.ProfileName), res.Warnings, nil
}
